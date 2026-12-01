package desktop

// 会话级保险箱 → Bash ToolEnv 注入（in-place 改共享 map，见 phase0-engine-notes）。

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/wt68/runcode/internal/protocol"
)

const vaultEnvTimeout = 5 * time.Minute

var (
	errVaultEnvCanceled = errors.New("用户取消了环境变量注入")
	errVaultEnvTimeout  = errors.New("等待确认注入超时")
	errVaultEnvMissing  = errors.New("保险箱中没有该凭据或无法解密")
	errVaultEnvNoLive   = errors.New("本会话工具环境尚未就绪，请重新打开会话后再试")
)

type vaultEnvPending struct {
	ch   chan bool
	name string
}

type vaultEnvBroker struct {
	emit    func(name string, payload any)
	timeout time.Duration
	mu      sync.Mutex
	pending map[string]*vaultEnvPending
}

func newVaultEnvBroker(emit func(string, any)) *vaultEnvBroker {
	return &vaultEnvBroker{
		emit: emit, timeout: vaultEnvTimeout,
		pending: map[string]*vaultEnvPending{},
	}
}

func (b *vaultEnvBroker) ask(ctx context.Context, sessionID string, view protocol.VaultEntryView, envKey, usernameEnvKey string) error {
	id := randomID()
	ch := make(chan bool, 1)
	b.mu.Lock()
	b.pending[id] = &vaultEnvPending{ch: ch, name: view.Name}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.pending, id)
		b.mu.Unlock()
		b.emit(protocol.EventVaultEnvDone, protocol.VaultEnvDone{ID: id})
	}()
	b.emit(protocol.EventVaultEnvRequest, protocol.VaultEnvRequest{
		ID: id, SessionID: sessionID, Name: view.Name,
		URL: view.URL, Username: view.Username, EnvKey: envKey, UsernameEnvKey: usernameEnvKey,
	})
	timer := time.NewTimer(b.timeout)
	defer timer.Stop()
	select {
	case ok := <-ch:
		if !ok {
			return errVaultEnvCanceled
		}
		return nil
	case <-timer.C:
		return errVaultEnvTimeout
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *vaultEnvBroker) answer(id string, accept bool) {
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

type vaultEnvUser struct{ app *App }

func (v vaultEnvUser) UseVaultEnv(ctx context.Context, sessionID, nameOrURL string) (string, error) {
	a := v.app
	if a == nil || a.vaultEnv == nil {
		return "", errors.New("保险箱环境注入通道未就绪")
	}
	nameOrURL = strings.TrimSpace(nameOrURL)
	if nameOrURL == "" {
		return "", errors.New("name 或 url 必填")
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		sessionID = a.liveSessionIDOrEmpty()
	}
	view, err := a.lookupVaultView(nameOrURL)
	if err != nil {
		return "", err
	}
	keys, err := vaultEnvKeysForView(view)
	if err != nil {
		return "", err
	}
	envKey := keys[0]
	usernameEnvKey := ""
	if len(keys) > 1 {
		usernameEnvKey = keys[1]
	}
	if err := a.vaultEnv.ask(ctx, sessionID, view, envKey, usernameEnvKey); err != nil {
		return "", err
	}
	if err := a.grantVaultEnv(sessionID, view.Name); err != nil {
		return "", err
	}
	return fmt.Sprintf("已将凭据 %s 注入本会话 Bash 环境变量 $%s。模型看不到明文；新开会话不会自动继承。", view.Name, envKey), nil
}

func (a *App) AnswerVaultEnv(id string) error {
	if a == nil || a.vaultEnv == nil {
		return wireError(errors.New("保险箱环境注入通道未就绪"))
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return wireError(errors.New("缺少请求 id"))
	}
	a.vaultEnv.answer(id, true)
	return nil
}

func (a *App) CancelVaultEnv(id string) error {
	if a == nil || a.vaultEnv == nil {
		return wireError(errors.New("保险箱环境注入通道未就绪"))
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return wireError(errors.New("缺少请求 id"))
	}
	a.vaultEnv.answer(id, false)
	return nil
}

func (a *App) lookupVaultView(nameOrURL string) (protocol.VaultEntryView, error) {
	cfg := loadRawConfig()
	idx, err := findVaultByEndpoint(cfg.VaultEntries, nameOrURL)
	if err != nil {
		return protocol.VaultEntryView{}, err
	}
	if idx < 0 {
		return protocol.VaultEntryView{}, errVaultEnvMissing
	}
	return vaultEntryView(cfg.VaultEntries[idx]), nil
}

// grantVaultEnv decrypts entry name into the session's live ToolEnv map (in-place).
func (a *App) grantVaultEnv(sessionID, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errVaultEnvMissing
	}
	plain, _, err := a.loadVaultPlaintext(name)
	if err != nil {
		return err
	}
	defer clearString(&plain)

	cfg := loadRawConfig()
	idx := findVaultByNameCI(cfg.VaultEntries, name, "")
	if idx < 0 {
		return errVaultEnvMissing
	}
	view := vaultEntryView(cfg.VaultEntries[idx])
	keys, err := vaultEnvKeysForEntry(cfg.VaultEntries[idx])
	if err != nil {
		return err
	}
	for i, e := range cfg.VaultEntries {
		if i == idx {
			continue
		}
		otherKeys, err := vaultEnvKeysForEntry(e)
		if err != nil {
			continue
		}
		if conflict := vaultEnvKeyConflict(keys, otherKeys); conflict != "" {
			return fmt.Errorf("环境变量名 %s 已被凭据 %s 占用", conflict, e.Name)
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.entryLocked(sessionID)
	if e == nil || e.closed {
		return errVaultEnvNoLive
	}
	if e.toolEnvLive == nil {
		return errVaultEnvNoLive
	}
	if e.vaultEnvKeys == nil {
		e.vaultEnvKeys = map[string]struct{}{}
	}
	for _, key := range keys {
		if _, owned := e.vaultEnvKeys[key]; owned {
			continue
		}
		if _, occupied := e.toolEnvLive[key]; occupied {
			return fmt.Errorf("环境变量 %s 已被本会话占用，保险箱不会覆盖它", key)
		}
	}
	envKey := keys[0]
	e.toolEnvLive[envKey] = plain
	e.vaultEnvKeys[envKey] = struct{}{}
	if len(keys) > 1 {
		usernameKey := keys[1]
		e.toolEnvLive[usernameKey] = strings.TrimSpace(view.Username)
		e.vaultEnvKeys[usernameKey] = struct{}{}
	}
	return nil
}

func (a *App) clearAllVaultInjects() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, e := range a.sessions {
		a.clearVaultInjectLocked(e)
	}
}

func (a *App) clearVaultInjectLocked(e *sessionEntry) {
	if e == nil || e.toolEnvLive == nil {
		return
	}
	for k := range e.vaultEnvKeys {
		delete(e.toolEnvLive, k)
	}
	e.vaultEnvKeys = nil
}

// sessionVaultEnvSnapshot returns a copy of granted vault env for tests (no secrets in names-only checks).
func (a *App) sessionVaultEnvKeys(sessionID string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.entryLocked(sessionID)
	if e == nil {
		return nil
	}
	out := make([]string, 0, len(e.vaultEnvKeys))
	for k := range e.vaultEnvKeys {
		out = append(out, k)
	}
	return out
}

func (a *App) sessionToolEnvGet(sessionID, key string) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	e := a.entryLocked(sessionID)
	if e == nil || e.toolEnvLive == nil {
		return "", false
	}
	v, ok := e.toolEnvLive[key]
	return v, ok
}
