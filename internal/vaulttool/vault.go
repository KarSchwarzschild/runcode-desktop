// Package vaulttool implements offer_vault_save：模型判断用户消息含凭据后，
// 提议写入本机保险箱。真正落盘前必须经宿主弹窗由用户确认。
//
// 不是 Composer 发送前启发式门闩；不是引擎 AskUser（答复会进历史）。
// 工具结果只含元数据，不含明文。本期不把条目注入 ToolEnv。
package vaulttool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"gitlab.ouc-online.com.cn/aibase/agentloop/tool"
)

// Name is the wire name the model calls.
const Name = "offer_vault_save"

// Offerer is the desktop side: validate against recent user text, prompt the user, save.
type Offerer interface {
	// OfferVaultSave blocks until the user accepts/rejects/times out, then persists on accept.
	// Returns a model-facing summary with no secret plaintext.
	OfferVaultSave(ctx context.Context, sessionID, name, label, secret string) (string, error)
}

type input struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Secret string `json:"secret"`
}

// Tool is offer_vault_save.
type Tool struct{ offer Offerer }

// New returns the tool backed by offer.
func New(offer Offerer) tool.Tool { return Tool{offer: offer} }

func (Tool) Name() string { return Name }

func (Tool) InputPresentation() tool.InputPresentation {
	return tool.InputPresentation{PrimaryField: "name"}
}

func (Tool) Description() string {
	return `Propose saving a credential from the user's recent messages into the local password vault.

Call this when the user has pasted or typed something that looks like an account password, API key, or similar secret and long-term storage would help. The user must confirm in the app dialog; you never receive the password back in the tool result.

Rules:
- secret MUST be an exact substring of a recent user message in this session (do not invent or transform values).
- name MUST be a shell-safe identifier (letters/digits/underscore, starting with a letter or underscore), e.g. DB_LOGIN or API_KEY.
- After a successful save, refer to the credential as 【本机凭据：NAME】 and do not repeat the plaintext.
- Saving does NOT inject the value into the terminal or authorize login. Do not claim the tools can use the password yet.`
}

func (Tool) InputSchema() tool.Schema {
	return tool.Schema{
		Type: tool.SchemaTypeObject,
		Properties: map[string]tool.Schema{
			"name": {
				Type:        tool.SchemaTypeString,
				Description: `Credential name, e.g. "PASSWORD" or "DB_LOGIN".`,
			},
			"label": {
				Type:        tool.SchemaTypeString,
				Description: "Optional human note (local only).",
			},
			"secret": {
				Type:        tool.SchemaTypeString,
				Description: "Exact secret text as it appeared in a recent user message.",
			},
		},
		Required:             []string{"name", "secret"},
		AdditionalProperties: false,
	}
}

func (Tool) IsConcurrencySafe() bool { return false }

func (t Tool) Run(ctx context.Context, raw json.RawMessage, tc *tool.Context, _ chan<- tool.Event) (tool.Result, error) {
	in, err := parse(raw)
	if err != nil {
		return tool.Result{}, err
	}
	if t.offer == nil {
		return tool.Result{}, errors.New("本机会话未启用密码保险箱提议工具")
	}
	sessionID := ""
	if tc != nil {
		sessionID = tc.SessionID
	}
	out, err := t.offer.OfferVaultSave(ctx, sessionID, in.Name, in.Label, in.Secret)
	if err != nil {
		// 返回带正文的 IsError，避免 UI 只显示「（无返回内容）」而把原因藏进模型侧。
		return tool.Result{
			IsError: true,
			Content: []tool.ResultContent{{Type: tool.ResultContentTypeText, Text: err.Error()}},
		}, nil
	}
	return tool.Result{Content: []tool.ResultContent{{Type: tool.ResultContentTypeText, Text: out}}}, nil
}

func parse(raw json.RawMessage) (input, error) {
	var in input
	if err := json.Unmarshal(raw, &in); err != nil {
		return input{}, fmt.Errorf("invalid offer_vault_save input: %w", err)
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Label = strings.TrimSpace(in.Label)
	// secret: do not trim — spaces may be significant; still reject empty
	if in.Name == "" {
		return input{}, errors.New("name is required")
	}
	if in.Secret == "" {
		return input{}, errors.New("secret is required")
	}
	return in, nil
}
