// Package vaulttool implements offer_vault_save：模型判断用户消息含凭据后，
// 提议写入本机保险箱。真正落盘前必须经宿主弹窗由用户确认。
//
// 一次调用保存一条登录凭据（url + username + password），不要把用户名和密码拆成两次。
// 不是 Composer 发送前启发式门闩；不是引擎 AskUser（答复会进历史）。
// 工具结果只含元数据，不含明文。注入走 use_vault_env / 保存后自动注入，不在本工具内完成。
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

// Offer is one proposed vault entry (login row).
type Offer struct {
	Name     string
	URL      string
	Username string
	Notes    string
	Secret   string
}

// Offerer is the desktop side: validate against recent user text, prompt the user, save.
type Offerer interface {
	// OfferVaultSave blocks until the user accepts/rejects/times out, then persists on accept.
	// Returns a model-facing summary with no secret plaintext.
	OfferVaultSave(ctx context.Context, sessionID string, offer Offer) (string, error)
}

type input struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	Username string `json:"username"`
	Notes    string `json:"notes"`
	Label    string `json:"label"` // 兼容旧客户端/模型
	Secret   string `json:"secret"`
}

// Tool is offer_vault_save.
type Tool struct{ offer Offerer }

// New returns the tool backed by offer.
func New(offer Offerer) tool.Tool { return Tool{offer: offer} }

func (Tool) Name() string { return Name }

func (Tool) InputPresentation() tool.InputPresentation {
	return tool.InputPresentation{PrimaryField: "url"}
}

func (Tool) Description() string {
	return `Propose saving one login credential from the user's recent messages into the local password vault.

Use a SINGLE call for a site login: url + username + secret(password). Do NOT call this twice to save username and password separately. Do NOT put the username into secret.

Call when the user pasted a password / API key (and optional site + username) and long-term storage would help. The user confirms in the app dialog; you never receive the password back in the tool result.

Rules:
- secret MUST be the password/key exact substring from a recent user message (never the username).
- url SHOULD be the site or server (e.g. http://127.0.0.1:8765/). If omitted, host may be inferred from notes.
- username is the login name when known (plain metadata, not secret).
- name is optional internal id; if omitted the host derives one from url.
- After success, refer to 【本机凭据：NAME】 and do not repeat plaintext.
- Saving alone does not inject unless the user enabled auto-inject; otherwise call use_vault_env.`
}

func (Tool) InputSchema() tool.Schema {
	return tool.Schema{
		Type: tool.SchemaTypeObject,
		Properties: map[string]tool.Schema{
			"url": {
				Type:        tool.SchemaTypeString,
				Description: `Website or server, e.g. "http://127.0.0.1:8765/".`,
			},
			"username": {
				Type:        tool.SchemaTypeString,
				Description: "Login username (not the password).",
			},
			"secret": {
				Type:        tool.SchemaTypeString,
				Description: "Exact password/key text from a recent user message (never the username).",
			},
			"notes": {
				Type:        tool.SchemaTypeString,
				Description: "Optional local note.",
			},
			"name": {
				Type:        tool.SchemaTypeString,
				Description: `Optional internal id, e.g. "SITE_LOGIN". Prefer omitting and letting the host derive from url.`,
			},
			"label": {
				Type:        tool.SchemaTypeString,
				Description: "Deprecated alias for notes.",
			},
		},
		Required:             []string{"secret"},
		AdditionalProperties: false,
	}
}

func (Tool) IsConcurrencySafe() bool { return false }

func (t Tool) Run(ctx context.Context, raw json.RawMessage, tc *tool.Context, _ chan<- tool.Event) (tool.Result, error) {
	in, err := parse(raw)
	if err != nil {
		// Soft error so the model sees the coaching text (e.g. don't split username/password).
		return tool.Result{
			IsError: true,
			Content: []tool.ResultContent{{Type: tool.ResultContentTypeText, Text: err.Error()}},
		}, nil
	}
	if t.offer == nil {
		return tool.Result{
			IsError: true,
			Content: []tool.ResultContent{{Type: tool.ResultContentTypeText, Text: "本机会话未启用密码保险箱提议工具"}},
		}, nil
	}
	sessionID := ""
	if tc != nil {
		sessionID = tc.SessionID
	}
	out, err := t.offer.OfferVaultSave(ctx, sessionID, in)
	if err != nil {
		return tool.Result{
			IsError: true,
			Content: []tool.ResultContent{{Type: tool.ResultContentTypeText, Text: err.Error()}},
		}, nil
	}
	return tool.Result{Content: []tool.ResultContent{{Type: tool.ResultContentTypeText, Text: out}}}, nil
}

func parse(raw json.RawMessage) (Offer, error) {
	var in input
	if err := json.Unmarshal(raw, &in); err != nil {
		return Offer{}, fmt.Errorf("invalid offer_vault_save input: %w", err)
	}
	notes := strings.TrimSpace(in.Notes)
	if notes == "" {
		notes = strings.TrimSpace(in.Label)
	}
	o := Offer{
		Name:     strings.TrimSpace(in.Name),
		URL:      strings.TrimSpace(in.URL),
		Username: strings.TrimSpace(in.Username),
		Notes:    notes,
		Secret:   in.Secret, // do not trim
	}
	if o.Secret == "" {
		return Offer{}, errors.New("secret（密码）必填")
	}
	if secretLooksLikeUsername(o) {
		return Offer{}, errors.New("secret 必须是密码，不能是用户名；请把登录名放在 username，并与 url、secret 一次提交")
	}
	if looksLikeUsernameOnlyOffer(o) {
		return Offer{}, errors.New("不要单独保存用户名。请一次调用 offer_vault_save，填写 url、username 与 secret（密码）")
	}
	if o.URL == "" && o.Name == "" && o.Notes == "" {
		return Offer{}, errors.New("请至少提供 url（网站或服务器）或 name")
	}
	return o, nil
}

func secretLooksLikeUsername(o Offer) bool {
	if o.Username != "" && o.Secret == o.Username {
		return true
	}
	// 模型常把 name=TESTUSER、secret=testuser 当成「存用户名」
	if o.Name != "" && strings.EqualFold(o.Secret, o.Name) && !looksLikeSecretName(o.Name) {
		return true
	}
	return false
}

func looksLikeSecretName(name string) bool {
	u := strings.ToUpper(name)
	return strings.Contains(u, "PASSWORD") ||
		strings.Contains(u, "PASSWD") ||
		strings.Contains(u, "SECRET") ||
		strings.Contains(u, "TOKEN") ||
		strings.Contains(u, "KEY") ||
		strings.Contains(u, "API")
}

func looksLikeUsernameOnlyOffer(o Offer) bool {
	blob := strings.ToLower(o.Name + " " + o.Notes + " " + o.URL)
	upperName := strings.ToUpper(o.Name)
	hasUserHint := strings.Contains(o.Notes, "用户名") ||
		strings.Contains(blob, "username") ||
		strings.HasSuffix(upperName, "_USERNAME") ||
		strings.HasSuffix(upperName, "_USER") ||
		strings.EqualFold(o.Name, "USERNAME") ||
		strings.EqualFold(o.Name, "USER") ||
		strings.EqualFold(o.Name, "LOGIN") ||
		strings.EqualFold(o.Name, "ACCOUNT")
	hasPassHint := strings.Contains(o.Notes, "密码") ||
		strings.Contains(blob, "password") ||
		strings.Contains(blob, "passwd") ||
		looksLikeSecretName(o.Name)
	// 标注为「用户名」且未标密码，且未单独给 username 字段 → 当作误拆
	if hasUserHint && !hasPassHint && o.Username == "" {
		return true
	}
	return false
}
