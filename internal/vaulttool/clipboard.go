package vaulttool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gitlab.ouc-online.com.cn/aibase/agentloop/tool"
)

// UseClipboard 是剪贴板用密的 wire name；脚本访问的主路径是 use_vault_env。
// 模型只能指定凭据名，不能指定命令/URL；结果不含明文。
const UseClipboard = "use_vault_clipboard"

// ClipboardUser is the desktop side of one-shot clipboard delivery.
type ClipboardUser interface {
	UseVaultClipboard(ctx context.Context, sessionID, name string) (string, error)
}

type clipboardInput struct {
	Name string `json:"name"`
}

// ClipboardTool copies one vault secret to the OS clipboard after user confirm.
type ClipboardTool struct{ user ClipboardUser }

// NewClipboard returns the use_vault_clipboard tool.
func NewClipboard(user ClipboardUser) tool.Tool { return ClipboardTool{user: user} }

func (ClipboardTool) Name() string { return UseClipboard }

func (ClipboardTool) InputPresentation() tool.InputPresentation {
	return tool.InputPresentation{PrimaryField: "name"}
}

func (ClipboardTool) Description() string {
	return `Copy one credential from the local password vault onto the system clipboard so the user can paste it themselves (login forms, etc.).

This is the fallback for manual paste. Prefer use_vault_env for scripts that can read Bash environment variables. You may only pass the credential name (e.g. PASSWORD). You never receive the plaintext. The user must confirm in the app dialog.

Do not claim this logs into servers or injects shell environment variables. After success, tell the user the secret is on the clipboard and they should paste it where needed, then clear the clipboard when done.`
}

func (ClipboardTool) InputSchema() tool.Schema {
	return tool.Schema{
		Type: tool.SchemaTypeObject,
		Properties: map[string]tool.Schema{
			"name": {
				Type:        tool.SchemaTypeString,
				Description: `Registered credential name, e.g. "PASSWORD".`,
			},
		},
		Required:             []string{"name"},
		AdditionalProperties: false,
	}
}

func (ClipboardTool) IsConcurrencySafe() bool { return false }

func (t ClipboardTool) Run(ctx context.Context, raw json.RawMessage, tc *tool.Context, _ chan<- tool.Event) (tool.Result, error) {
	var in clipboardInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return softErr(fmt.Sprintf("invalid use_vault_clipboard input: %v", err))
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return softErr("name is required")
	}
	if t.user == nil {
		return softErr("保险箱用密通道未就绪")
	}
	sessionID := ""
	if tc != nil {
		sessionID = tc.SessionID
	}
	out, err := t.user.UseVaultClipboard(ctx, sessionID, in.Name)
	if err != nil {
		return tool.Result{
			IsError: true,
			Content: []tool.ResultContent{{Type: tool.ResultContentTypeText, Text: err.Error()}},
		}, nil
	}
	return tool.Result{Content: []tool.ResultContent{{Type: tool.ResultContentTypeText, Text: out}}}, nil
}
