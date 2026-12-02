package desktop

// 模型 offer_vault_save → 弹窗确认 → 写入保险箱。
// 对话已有密：明文只留在本函数栈上，不进确认事件；缺密：弹窗收密经 Answer 回传。
// 一次提议对应一条登录凭据（url / username / password / notes）。

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/wt68/runcode/internal/protocol"
	"github.com/wt68/runcode/internal/vaulttool"
	"gitlab.ouc-online.com.cn/aibase/agentloop/llm"
)

const vaultOfferTimeout = 5 * time.Minute

var (
	errVaultOfferCanceled  = errors.New("用户取消了保存到保险箱")
	errVaultOfferTimeout   = errors.New("等待确认保存超时")
	errVaultOfferNotInUser = errors.New("secret 未出现在本会话近期用户消息中，拒绝保存（请使用用户原文中的片段）")
)

type vaultOfferAnswer struct {
	accept   bool
	name     string
	url      string
	username string
	notes    string
	envKey   string
	password string
}

type vaultOfferBroker struct {
	prompt *vaultPromptBroker[vaultOfferAnswer]
}

func newVaultOfferBroker(emit func(string, any)) *vaultOfferBroker {
	return &vaultOfferBroker{
		prompt: newVaultPromptBroker(
			emit,
			protocol.EventVaultOfferRequest,
			protocol.EventVaultOfferDone,
			vaultOfferTimeout,
			errVaultOfferTimeout,
			errVaultOfferCanceled,
			func(ans vaultOfferAnswer) bool { return ans.accept },
		),
	}
}

func (b *vaultOfferBroker) ask(ctx context.Context, sessionID string, offer vaulttool.Offer, autoInject, needsPassword bool) (vaultOfferAnswer, error) {
	id := randomID()
	return b.prompt.ask(ctx, id, protocol.VaultOfferRequest{
		ID:            id,
		SessionID:     sessionID,
		Name:          offer.Name,
		URL:           offer.URL,
		Username:      offer.Username,
		Notes:         offer.Notes,
		EnvKey:        offer.EnvKey,
		Reason:        offer.Reason,
		NeedsPassword: needsPassword,
		AutoInject:    autoInject,
	})
}

func (b *vaultOfferBroker) answer(id string, ans vaultOfferAnswer) {
	ans.accept = true
	b.prompt.answer(id, ans)
}

func (b *vaultOfferBroker) cancel(id string) {
	b.prompt.cancel(id, vaultOfferAnswer{accept: false})
}

// vaultOfferer 单独类型，避免在 App 上导出带 context 的方法被 Wails/protogen 当成命令。
type vaultOfferer struct{ app *App }

func (v vaultOfferer) OfferVaultSave(ctx context.Context, sessionID string, offer vaulttool.Offer) (string, error) {
	a := v.app
	if a == nil || a.vaultOffer == nil {
		return "", errors.New("保险箱提议通道未就绪")
	}
	if !vaultOfferSaveEnabled(loadRawConfig()) {
		return "", errors.New("用户已关闭「提示保存密码和密钥」；可在设置页手动添加密码")
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		sessionID = a.liveSessionIDOrEmpty()
	}
	if offer.URL == "" {
		if host := extractHostish(offer.Notes); host != "" {
			offer.URL = host
		} else if offer.Name != "" {
			offer.URL = offer.Name
		}
	}
	needsPassword := offer.Secret == ""
	if !needsPassword {
		if existing := a.vaultNameForCredential(offer.Secret, offer.URL, offer.Username); existing != "" {
			return fmt.Sprintf("该凭据已在本机保险箱中（name=%s）。请改用【本机凭据：%s】引用，勿再复述明文。", existing, existing), nil
		}
		if !a.userTextContainsSecret(sessionID, offer.Secret) {
			return "", errVaultOfferNotInUser
		}
	}
	autoInject := vaultAutoLoginEnabled(loadRawConfig())
	ans, err := a.vaultOffer.ask(ctx, sessionID, offer, autoInject, needsPassword)
	if err != nil {
		return "", err
	}
	secret := offer.Secret
	if needsPassword {
		secret = ans.password
	}
	if strings.TrimSpace(secret) == "" {
		return "", errors.New("密码不能为空")
	}
	url := strings.TrimSpace(ans.url)
	if url == "" {
		url = offer.URL
	}
	if url == "" {
		url = offer.Name
	}
	username := strings.TrimSpace(ans.username)
	if username == "" {
		username = offer.Username
	}
	notes := strings.TrimSpace(ans.notes)
	if notes == "" {
		notes = offer.Notes
	}
	envKey := strings.TrimSpace(ans.envKey)
	if envKey == "" {
		envKey = offer.EnvKey
	}
	saveName := strings.TrimSpace(ans.name)
	if saveName == "" {
		saveName = strings.TrimSpace(offer.Name)
	}
	req := protocol.SaveVaultEntryRequest{
		Name:     saveName,
		URL:      url,
		Username: username,
		Notes:    notes,
		EnvKey:   envKey,
		Value:    secret,
	}
	if saveName != "" {
		if id := a.vaultIDByName(saveName); id != "" {
			req.ID = id
		}
	}
	_, saved, _, err := a.saveVaultEntry(req)
	if err != nil {
		return "", err
	}
	id, name := saved.ID, saved.Name
	env := effectiveVaultEnvKey(saved)
	injectNote := "；未自动注入（可调用 use_vault_env 或开启保存后自动注入）"
	if autoInject {
		if gerr := a.grantVaultEnv(sessionID, name); gerr != nil {
			injectNote = "；自动注入失败: " + gerr.Error()
		} else {
			injectNote = fmt.Sprintf("；已注入本会话 Bash 环境变量 $%s", env)
		}
	}
	return fmt.Sprintf("已存入本机保险箱：name=%s id=%s url=%s envKey=%s。请改用【本机凭据：%s】引用，勿再复述明文%s。",
		name, id, url, env, name, injectNote), nil
}

func (a *App) AnswerVaultOffer(req protocol.AnswerVaultOfferRequest) error {
	if a == nil || a.vaultOffer == nil {
		return wireError(errors.New("保险箱提议通道未就绪"))
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return wireError(errors.New("缺少请求 id"))
	}
	a.vaultOffer.answer(id, vaultOfferAnswer{
		name:     strings.TrimSpace(req.Name),
		url:      strings.TrimSpace(req.URL),
		username: strings.TrimSpace(req.Username),
		notes:    strings.TrimSpace(req.Notes),
		envKey:   strings.TrimSpace(req.EnvKey),
		password: req.Password, // do not trim passwords
	})
	return nil
}

func (a *App) CancelVaultOffer(id string) error {
	if a == nil || a.vaultOffer == nil {
		return wireError(errors.New("保险箱提议通道未就绪"))
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return wireError(errors.New("缺少请求 id"))
	}
	a.vaultOffer.cancel(id)
	return nil
}

func (a *App) userTextContainsSecret(sessionID, secret string) bool {
	if secret == "" {
		return false
	}
	a.mu.Lock()
	e := a.entryLocked(sessionID)
	last, raw := "", ""
	if e != nil {
		last = e.lastUserText
		raw = e.lastUserTextRaw
	}
	a.mu.Unlock()
	if raw != "" && strings.Contains(raw, secret) {
		return true
	}
	if last != "" && strings.Contains(last, secret) {
		return true
	}
	sess, err := a.sessionHandleOf(sessionID)
	if err != nil {
		return false
	}
	hist := sess.History()
	const maxScan = 32
	n := 0
	for i := len(hist) - 1; i >= 0 && n < maxScan; i-- {
		m := hist[i]
		if m.Role != llm.RoleUser {
			continue
		}
		n++
		if userMessageContains(m, secret) {
			return true
		}
	}
	return false
}

func (a *App) vaultNameForCredential(secret, rawURL, username string) string {
	if a == nil || secret == "" {
		return ""
	}
	username = strings.TrimSpace(username)
	wantURL, wantURLOK := normalizeVaultEndpoint(rawURL)
	for _, e := range loadRawConfig().VaultEntries {
		if e.ValueProtected == "" || e.Name == "" || strings.TrimSpace(e.Username) != username {
			continue
		}
		if wantURLOK {
			gotURL, ok := normalizeVaultEndpoint(vaultEntryURL(e))
			if !ok || !vaultEndpointMatches(wantURL, gotURL) {
				continue
			}
		} else if !strings.EqualFold(strings.TrimRight(vaultEntryURL(e), "/"), strings.TrimRight(strings.TrimSpace(rawURL), "/")) {
			continue
		}
		plain, ok := unprotectSecret(e.ValueProtected)
		if ok && plain == secret {
			return e.Name
		}
	}
	return ""
}

func (a *App) vaultIDByName(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	entries := loadRawConfig().VaultEntries
	idx := findVaultByNameCI(entries, name, "")
	if idx < 0 {
		return ""
	}
	return entries[idx].ID
}

func extractHostish(s string) string {
	s = strings.TrimSpace(s)
	for _, p := range []string{"http://", "https://"} {
		if i := strings.Index(s, p); i >= 0 {
			rest := s[i:]
			if end := strings.IndexAny(rest, " \t\n\r，。；;"); end > 0 {
				rest = rest[:end]
			}
			return strings.TrimRight(rest, "/")
		}
	}
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			j := i
			for j < len(s) && (s[j] == '.' || s[j] == ':' || (s[j] >= '0' && s[j] <= '9') || (s[j] >= 'a' && s[j] <= 'z') || (s[j] >= 'A' && s[j] <= 'Z') || s[j] == '-') {
				j++
			}
			frag := s[i:j]
			if strings.Contains(frag, ".") || strings.Contains(frag, ":") {
				return frag
			}
		}
	}
	return ""
}

func userMessageContains(m llm.Message, secret string) bool {
	for _, b := range m.Content {
		if b.Type == llm.ContentBlockTypeText && strings.Contains(b.Text, secret) {
			return true
		}
	}
	return false
}
