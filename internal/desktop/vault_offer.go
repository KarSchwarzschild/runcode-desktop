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
	list, err := a.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name:  saveName,
		URL:   saveName,
		Notes: ans.label,
		Value: secret,
	})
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
	last := ""
	if e != nil {
		last = e.lastUserText
	}
	a.mu.Unlock()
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

func userMessageContains(m llm.Message, secret string) bool {
	for _, b := range m.Content {
		if b.Type == llm.ContentBlockTypeText && strings.Contains(b.Text, secret) {
			return true
		}
	}
	return false
}
