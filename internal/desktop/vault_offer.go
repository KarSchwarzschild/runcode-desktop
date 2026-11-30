package desktop

// 模型 offer_vault_save → 弹窗确认 → 写入保险箱。
// 明文只在 pending 与确认事件载荷里短暂存在；工具回给模型的字符串不含明文。

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/wt68/runcode/internal/protocol"
	"gitlab.ouc-online.com.cn/aibase/agentloop/llm"
)

const vaultOfferTimeout = 5 * time.Minute

var (
	errVaultOfferCanceled  = errors.New("用户取消了保存到保险箱")
	errVaultOfferTimeout   = errors.New("等待确认保存超时")
	errVaultOfferNotInUser = errors.New("secret 未出现在本会话近期用户消息中，拒绝保存（请使用用户原文中的片段）")
)

type vaultOfferAnswer struct {
	accept bool
	name   string
	label  string
}

type vaultOfferPending struct {
	ch     chan vaultOfferAnswer
	secret string
}

type vaultOfferBroker struct {
	emit    func(name string, payload any)
	timeout time.Duration

	mu      sync.Mutex
	pending map[string]*vaultOfferPending
}

func newVaultOfferBroker(emit func(string, any)) *vaultOfferBroker {
	return &vaultOfferBroker{
		emit:    emit,
		timeout: vaultOfferTimeout,
		pending: map[string]*vaultOfferPending{},
	}
}

func (b *vaultOfferBroker) ask(ctx context.Context, sessionID, name, label, secret string) (vaultOfferAnswer, error) {
	id := randomID()
	ch := make(chan vaultOfferAnswer, 1)
	b.mu.Lock()
	b.pending[id] = &vaultOfferPending{ch: ch, secret: secret}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.pending, id)
		b.mu.Unlock()
		b.emit(protocol.EventVaultOfferDone, protocol.VaultOfferDone{ID: id})
	}()
	b.emit(protocol.EventVaultOfferRequest, protocol.VaultOfferRequest{
		ID: id, SessionID: sessionID, Name: name, Label: label, Secret: secret,
	})

	timer := time.NewTimer(b.timeout)
	defer timer.Stop()
	select {
	case ans := <-ch:
		if !ans.accept {
			return ans, errVaultOfferCanceled
		}
		return ans, nil
	case <-timer.C:
		return vaultOfferAnswer{}, errVaultOfferTimeout
	case <-ctx.Done():
		return vaultOfferAnswer{}, ctx.Err()
	}
}

func (b *vaultOfferBroker) answer(id, name, label string) {
	b.mu.Lock()
	p := b.pending[id]
	b.mu.Unlock()
	if p == nil {
		return
	}
	select {
	case p.ch <- vaultOfferAnswer{accept: true, name: name, label: label}:
	default:
	}
}

func (b *vaultOfferBroker) cancel(id string) {
	b.mu.Lock()
	p := b.pending[id]
	b.mu.Unlock()
	if p == nil {
		return
	}
	select {
	case p.ch <- vaultOfferAnswer{accept: false}:
	default:
	}
}

// vaultOfferer 单独类型，避免在 App 上导出带 context 的方法被 Wails/protogen 当成命令。
type vaultOfferer struct{ app *App }

func (v vaultOfferer) OfferVaultSave(ctx context.Context, sessionID, name, label, secret string) (string, error) {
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
	// 已有相同明文：视为成功，避免「发送已脱敏 → 校验失败」死循环。
	if existing := a.vaultNameForPlaintext(secret); existing != "" {
		return fmt.Sprintf("该凭据已在本机保险箱中（name=%s）。请改用【本机凭据：%s】引用，勿再复述明文。", existing, existing), nil
	}
	if !a.userTextContainsSecret(sessionID, secret) {
		return "", errVaultOfferNotInUser
	}
	ans, err := a.vaultOffer.ask(ctx, sessionID, name, label, secret)
	if err != nil {
		return "", err
	}
	saveName := strings.TrimSpace(ans.name)
	if saveName == "" {
		saveName = name
	}
	url := saveName
	notes := ans.label
	// 备注里若带 host/URL，用作列表展示地址。
	if host := extractHostish(notes); host != "" {
		url = host
	}
	req := protocol.SaveVaultEntryRequest{
		Name:  saveName,
		URL:   url,
		Notes: notes,
		Value: secret,
	}
	// 同名则更新，避免二次提议因重名失败。
	if id := a.vaultIDByName(saveName); id != "" {
		req.ID = id
	}
	list, err := a.SaveVaultEntry(req)
	if err != nil {
		return "", err
	}
	id := ""
	for _, e := range list.Entries {
		if strings.EqualFold(e.Name, saveName) {
			id = e.ID
			break
		}
	}
	return fmt.Sprintf("已存入本机保险箱：name=%s id=%s。请改用【本机凭据：%s】引用，勿再复述明文。保存≠注入终端或授权登录。", saveName, id, saveName), nil
}

func (a *App) AnswerVaultOffer(req protocol.AnswerVaultOfferRequest) error {
	if a == nil || a.vaultOffer == nil {
		return wireError(errors.New("保险箱提议通道未就绪"))
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return wireError(errors.New("缺少请求 id"))
	}
	a.vaultOffer.answer(id, req.Name, req.Label)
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
	if a.vaultNameForPlaintext(secret) != "" {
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

func (a *App) vaultNameForPlaintext(secret string) string {
	if a == nil || secret == "" {
		return ""
	}
	for _, e := range loadRawConfig().VaultEntries {
		if e.ValueProtected == "" || e.Name == "" {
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
	// 形如 127.0.0.1:8765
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
