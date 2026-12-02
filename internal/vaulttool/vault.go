// Package vaulttool implements offer_vault_save：把登录凭据写入本机保险箱。
//
// 两种入口同一工具：
//   - 对话里已有密码：传 secret（须为近期用户原文片段）+ url/username；
//   - 对话里没有密码：省略 secret，只传 url（与可选 username），由弹窗收密。
//
// 真正落盘前必须经宿主弹窗由用户确认。工具结果只含元数据，不含明文。
// 注入走 use_vault_env / 保存后自动注入，不在本工具内完成。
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
	EnvKey   string
	Reason   string
	Secret   string // empty → UI collects password
}

// Offerer is the desktop side: validate, prompt the user, save.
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
	EnvKey   string `json:"envKey"`
	Reason   string `json:"reason"`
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
	return `Propose saving one login credential into the local password vault (user confirms in-app).

One call = one site login (url + username + password). Do NOT split username and password across two calls. Do NOT put the username into secret.

Two modes:
- Chat already contains the password: pass secret as the exact substring from a recent user message, plus url/username when known.
- Chat has no password: omit secret, pass url (required). The app dialog collects the password; never put it in tool args.

After success, refer to 【本机凭据：NAME】 and do not repeat plaintext. Saving alone does not inject unless the user enabled auto-inject; otherwise call use_vault_env.`
}

func (Tool) InputSchema() tool.Schema {
	return tool.Schema{
		Type: tool.SchemaTypeObject,
		Properties: map[string]tool.Schema{
			"url": {
				Type:        tool.SchemaTypeString,
				Description: `Website or server, e.g. "http://127.0.0.1:8765/". Required when secret is omitted.`,
			},
			"username": {
				Type:        tool.SchemaTypeString,
				Description: "Login username (not the password).",
			},
			"secret": {
				Type:        tool.SchemaTypeString,
				Description: "Exact password/key from a recent user message. Omit when the user must type it in the dialog.",
			},
			"notes": {
				Type:        tool.SchemaTypeString,
				Description: "Optional local note.",
			},
			"envKey": {
				Type:        tool.SchemaTypeString,
				Description: `Optional Bash env var name, e.g. "SSH_PASSWORD".`,
			},
			"reason": {
				Type:        tool.SchemaTypeString,
				Description: "Short reason shown when the dialog must collect a password.",
			},
			"name": {
				Type:        tool.SchemaTypeString,
				Description: `Optional internal id. Prefer omitting and letting the host derive from url.`,
			},
		},
		AdditionalProperties: false,
	}
}

func (Tool) IsConcurrencySafe() bool { return false }

func (t Tool) Run(ctx context.Context, raw json.RawMessage, tc *tool.Context, _ chan<- tool.Event) (tool.Result, error) {
	in, err := parse(raw)
	if err != nil {
		return softErr(err.Error())
	}
	if t.offer == nil {
		return softErr("本机会话未启用密码保险箱提议工具")
	}
	sessionID := ""
	if tc != nil {
		sessionID = tc.SessionID
	}
	out, err := t.offer.OfferVaultSave(ctx, sessionID, in)
	if err != nil {
		return softErr(err.Error())
	}
	return tool.Result{Content: []tool.ResultContent{{Type: tool.ResultContentTypeText, Text: out}}}, nil
}

func parse(raw json.RawMessage) (Offer, error) {
	var in input
	if err := json.Unmarshal(raw, &in); err != nil {
		return Offer{}, fmt.Errorf("invalid offer_vault_save input: %w", err)
	}
	o := Offer{
		Name:     strings.TrimSpace(in.Name),
		URL:      strings.TrimSpace(in.URL),
		Username: strings.TrimSpace(in.Username),
		Notes:    strings.TrimSpace(in.Notes),
		EnvKey:   strings.TrimSpace(in.EnvKey),
		Reason:   strings.TrimSpace(in.Reason),
		Secret:   in.Secret, // do not trim
	}
	if o.Secret == "" {
		if o.URL == "" {
			return Offer{}, errors.New("缺密收密时 url 必填；若对话已有密码请传 secret")
		}
		return o, nil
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

func softErr(msg string) (tool.Result, error) {
	return tool.Result{
		IsError: true,
		Content: []tool.ResultContent{{Type: tool.ResultContentTypeText, Text: msg}},
	}, nil
}

func secretLooksLikeUsername(o Offer) bool {
	if o.Username != "" && o.Secret == o.Username {
		return true
	}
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
	if hasUserHint && !hasPassHint && o.Username == "" {
		return true
	}
	return false
}
