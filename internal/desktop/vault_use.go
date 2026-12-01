package desktop

// P1 切片 B：唯一受信用密 —— 将保险箱条目复制到系统剪贴板。
// 模型只传 name；明文不进工具结果、不进确认事件；不写入 ToolEnv。

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/atotto/clipboard"
	"github.com/wt68/runcode/internal/protocol"
)

const vaultUseTimeout = 5 * time.Minute

var (
	errVaultUseCanceled = errors.New("用户取消了复制到剪贴板")
	errVaultUseTimeout  = errors.New("等待确认复制超时")
	errVaultUseMissing  = errors.New("保险箱中没有该凭据或无法解密")
)

type vaultUsePending struct {
	ch   chan bool // true=accept
	name string
}

type vaultUseBroker struct {
	emit    func(name string, payload any)
	timeout time.Duration

	mu      sync.Mutex
	pending map[string]*vaultUsePending
}

func newVaultUseBroker(emit func(string, any)) *vaultUseBroker {
	return &vaultUseBroker{
		emit:    emit,
		timeout: vaultUseTimeout,
		pending: map[string]*vaultUsePending{},
	}
}

func (b *vaultUseBroker) ask(ctx context.Context, sessionID, name, label string) error {
	id := randomID()
	ch := make(chan bool, 1)
	b.mu.Lock()
	b.pending[id] = &vaultUsePending{ch: ch, name: name}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.pending, id)
		b.mu.Unlock()
		b.emit(protocol.EventVaultUseDone, protocol.VaultUseDone{ID: id})
	}()
	b.emit(protocol.EventVaultUseRequest, protocol.VaultUseRequest{
		ID: id, SessionID: sessionID, Name: name, Label: label, Action: "clipboard",
	})

	timer := time.NewTimer(b.timeout)
	defer timer.Stop()
	select {
	case ok := <-ch:
		if !ok {
			return errVaultUseCanceled
		}
		return nil
	case <-timer.C:
		return errVaultUseTimeout
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *vaultUseBroker) answer(id string, accept bool) {
	b.mu.Lock()
	p := b.pending[id]
	b.mu.Unlock()
	if p == nil {
		return
	}
	select {
	case p.ch <- accept:
	default:
	}
}

type vaultClipboardUser struct {
	app            *App
	writeClipboard func(string) error
}

func (v vaultClipboardUser) UseVaultClipboard(ctx context.Context, sessionID, name string) (string, error) {
	a := v.app
	if a == nil || a.vaultUse == nil {
		return "", errors.New("保险箱用密通道未就绪")
	}
	name = strings.TrimSpace(name)
	if err := validateVaultName(name); err != nil {
		return "", err
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		sessionID = a.liveSessionIDOrEmpty()
	}

	// 先核验条目存在并取备注供弹窗；真正解密推迟到用户确认之后。
	label, err := a.vaultEntryLabel(name)
	if err != nil {
		return "", err
	}
	if err := a.vaultUse.ask(ctx, sessionID, name, label); err != nil {
		return "", err
	}
	plain, _, err := a.loadVaultPlaintext(name)
	if err != nil {
		return "", err
	}
	defer clearString(&plain)
	writeClipboard := v.writeClipboard
	if writeClipboard == nil {
		writeClipboard = clipboard.WriteAll
	}
	if err := writeClipboard(plain); err != nil {
		return "", fmt.Errorf("写入剪贴板失败: %w", err)
	}
	return fmt.Sprintf("已将凭据 %s 复制到系统剪贴板。请提醒用户自行粘贴到目标处，用完后清空剪贴板。明文未返回给模型，也未注入终端环境。", name), nil
}

func (a *App) AnswerVaultUse(id string) error {
	if a == nil || a.vaultUse == nil {
		return wireError(errors.New("保险箱用密通道未就绪"))
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return wireError(errors.New("缺少请求 id"))
	}
	a.vaultUse.answer(id, true)
	return nil
}

func (a *App) CancelVaultUse(id string) error {
	if a == nil || a.vaultUse == nil {
		return wireError(errors.New("保险箱用密通道未就绪"))
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return wireError(errors.New("缺少请求 id"))
	}
	a.vaultUse.answer(id, false)
	return nil
}

func (a *App) vaultEntryLabel(name string) (string, error) {
	cfg := loadRawConfig()
	idx := findVaultByNameCI(cfg.VaultEntries, name, "")
	if idx < 0 {
		return "", errVaultUseMissing
	}
	return vaultEntryNotes(cfg.VaultEntries[idx]), nil
}

func (a *App) loadVaultPlaintext(name string) (plain, label string, err error) {
	cfg := loadRawConfig()
	idx := findVaultByNameCI(cfg.VaultEntries, name, "")
	if idx < 0 {
		return "", "", errVaultUseMissing
	}
	e := cfg.VaultEntries[idx]
	if e.ValueProtected == "" {
		return "", "", errVaultUseMissing
	}
	p, ok := unprotectSecret(e.ValueProtected)
	if !ok || p == "" {
		return "", "", errVaultUseMissing
	}
	return p, vaultEntryNotes(e), nil
}

func clearString(s *string) {
	if s == nil || *s == "" {
		return
	}
	b := []byte(*s)
	for i := range b {
		b[i] = 0
	}
	*s = string(b[:0])
	_ = utf8.ValidString(*s)
}
