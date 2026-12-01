package vaulttool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gitlab.ouc-online.com.cn/aibase/agentloop/tool"
)

// CollectName is the wire name for missing-password collection.
const CollectName = "collect_vault_secret"

// CollectDraft is metadata the model may suggest; password comes only from the UI.
type CollectDraft struct {
	URL      string
	Username string
	Notes    string
	EnvKey   string
	Reason   string
}

// Collector prompts the user for a password that was not in chat.
type Collector interface {
	CollectVaultSecret(ctx context.Context, sessionID string, draft CollectDraft) (string, error)
}

type collectInput struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Notes    string `json:"notes"`
	EnvKey   string `json:"envKey"`
	Reason   string `json:"reason"`
	Secret   string `json:"secret"` // rejected if non-empty
}

// CollectTool is collect_vault_secret.
type CollectTool struct{ collect Collector }

// NewCollect returns the collect_vault_secret tool.
func NewCollect(c Collector) tool.Tool { return CollectTool{collect: c} }

func (CollectTool) Name() string { return CollectName }

func (CollectTool) InputPresentation() tool.InputPresentation {
	return tool.InputPresentation{PrimaryField: "url"}
}

func (CollectTool) Description() string {
	return `Ask the user to enter a password/key into the local vault when the chat does NOT already contain the secret.

Use when a Bash/script needs to log into a server but no password was pasted. Do NOT put the password in tool arguments — the app dialog collects it. Prefer offer_vault_save when the user already pasted the secret in chat.

After success, refer to 【本机凭据：NAME】. Saving may inject into this session's Bash env if the user enabled auto-inject or later calls use_vault_env.`
}

func (CollectTool) InputSchema() tool.Schema {
	return tool.Schema{
		Type: tool.SchemaTypeObject,
		Properties: map[string]tool.Schema{
			"url": {
				Type:        tool.SchemaTypeString,
				Description: `Website or server, e.g. "http://127.0.0.1:8765/" or "host:port".`,
			},
			"username": {Type: tool.SchemaTypeString, Description: "Login username if known."},
			"notes":    {Type: tool.SchemaTypeString, Description: "Optional note."},
			"envKey":   {Type: tool.SchemaTypeString, Description: `Optional Bash env var name, e.g. "SSH_PASSWORD".`},
			"reason":   {Type: tool.SchemaTypeString, Description: "Short reason shown to the user."},
		},
		Required:             []string{"url"},
		AdditionalProperties: false,
	}
}

func (CollectTool) IsConcurrencySafe() bool { return false }

func (t CollectTool) Run(ctx context.Context, raw json.RawMessage, tc *tool.Context, _ chan<- tool.Event) (tool.Result, error) {
	var in collectInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return softErr(fmt.Sprintf("invalid collect_vault_secret input: %v", err))
	}
	if strings.TrimSpace(in.Secret) != "" {
		return softErr("collect_vault_secret 不得在工具参数中携带 secret；请让用户在弹窗中输入密码")
	}
	draft := CollectDraft{
		URL:      strings.TrimSpace(in.URL),
		Username: strings.TrimSpace(in.Username),
		Notes:    strings.TrimSpace(in.Notes),
		EnvKey:   strings.TrimSpace(in.EnvKey),
		Reason:   strings.TrimSpace(in.Reason),
	}
	if draft.URL == "" {
		return softErr("url（网站或服务器）必填")
	}
	if t.collect == nil {
		return softErr("本机会话未启用缺密收密工具")
	}
	sessionID := ""
	if tc != nil {
		sessionID = tc.SessionID
	}
	out, err := t.collect.CollectVaultSecret(ctx, sessionID, draft)
	if err != nil {
		return softErr(err.Error())
	}
	return tool.Result{Content: []tool.ResultContent{{Type: tool.ResultContentTypeText, Text: out}}}, nil
}

func softErr(msg string) (tool.Result, error) {
	return tool.Result{
		IsError: true,
		Content: []tool.ResultContent{{Type: tool.ResultContentTypeText, Text: msg}},
	}, nil
}
