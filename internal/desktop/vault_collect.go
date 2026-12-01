package desktop

// collect_vault_secret：缺密时弹窗收密 → 入库（可选自动注入本会话 ToolEnv）。

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/wt68/runcode/internal/protocol"
	"github.com/wt68/runcode/internal/vaulttool"
)

const vaultCollectTimeout = 5 * time.Minute

var (
	errVaultCollectCanceled = errors.New("用户取消了输入密码")
	errVaultCollectTimeout  = errors.New("等待输入密码超时")
)

type vaultCollectAnswer struct {
	accept   bool
	url      string
	username string
	notes    string
	envKey   string
	name     string
	password string
}

type vaultCollectPending struct {
	ch chan vaultCollectAnswer
}

type vaultCollectBroker struct {
	emit    func(name string, payload any)
	timeout time.Duration
	mu      sync.Mutex
	pending map[string]*vaultCollectPending
}

func newVaultCollectBroker(emit func(string, any)) *vaultCollectBroker {
	return &vaultCollectBroker{
		emit:    emit,
		timeout: vaultCollectTimeout,
		pending: map[string]*vaultCollectPending{},
	}
}

func (b *vaultCollectBroker) ask(ctx context.Context, sessionID string, draft vaulttool.CollectDraft) (vaultCollectAnswer, error) {
	id := randomID()
	ch := make(chan vaultCollectAnswer, 1)
	b.mu.Lock()
	b.pending[id] = &vaultCollectPending{ch: ch}
	b.mu.Unlock()
	defer func() {
		b.mu.Lock()
		delete(b.pending, id)
		b.mu.Unlock()
		b.emit(protocol.EventVaultCollectDone, protocol.VaultCollectDone{ID: id})
	}()
	b.emit(protocol.EventVaultCollectRequest, protocol.VaultCollectRequest{
		ID: id, SessionID: sessionID,
		URL: draft.URL, Username: draft.Username, Notes: draft.Notes,
		EnvKey: draft.EnvKey, Reason: draft.Reason,
	})
	timer := time.NewTimer(b.timeout)
	defer timer.Stop()
	select {
	case ans := <-ch:
		if !ans.accept {
			return ans, errVaultCollectCanceled
		}
		return ans, nil
	case <-timer.C:
		return vaultCollectAnswer{}, errVaultCollectTimeout
	case <-ctx.Done():
		return vaultCollectAnswer{}, ctx.Err()
	}
}

func (b *vaultCollectBroker) answer(id string, ans vaultCollectAnswer) {
	b.mu.Lock()
	p := b.pending[id]
	b.mu.Unlock()
	if p == nil {
		return
	}
	ans.accept = true
	select {
	case p.ch <- ans:
	default:
	}
}

func (b *vaultCollectBroker) cancel(id string) {
	b.mu.Lock()
	p := b.pending[id]
	b.mu.Unlock()
	if p == nil {
		return
	}
	select {
	case p.ch <- vaultCollectAnswer{accept: false}:
	default:
	}
}

type vaultCollector struct{ app *App }

func (v vaultCollector) CollectVaultSecret(ctx context.Context, sessionID string, draft vaulttool.CollectDraft) (string, error) {
	a := v.app
	if a == nil || a.vaultCollect == nil {
		return "", errors.New("缺密收密通道未就绪")
	}
	if !vaultOfferSaveEnabled(loadRawConfig()) {
		return "", errors.New("用户已关闭「提示保存密码和密钥」；可在设置页手动添加密码")
	}
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		sessionID = a.liveSessionIDOrEmpty()
	}
	ans, err := a.vaultCollect.ask(ctx, sessionID, draft)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(ans.password) == "" {
		return "", errors.New("密码不能为空")
	}
	url := strings.TrimSpace(ans.url)
	if url == "" {
		url = draft.URL
	}
	username := strings.TrimSpace(ans.username)
	if username == "" {
		username = draft.Username
	}
	notes := strings.TrimSpace(ans.notes)
	if notes == "" {
		notes = draft.Notes
	}
	envKey := strings.TrimSpace(ans.envKey)
	if envKey == "" {
		envKey = draft.EnvKey
	}
	list, err := a.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name: strings.TrimSpace(ans.name), URL: url, Username: username,
		Notes: notes, EnvKey: envKey, Value: ans.password,
	})
	if err != nil {
		return "", err
	}
	name, id, env := "", "", envKey
	for _, e := range list.Entries {
		if strings.EqualFold(e.URL, url) && e.Username == username {
			name, id, env = e.Name, e.ID, effectiveVaultEnvKey(e)
			break
		}
	}
	if name == "" && len(list.Entries) > 0 {
		e := list.Entries[len(list.Entries)-1]
		name, id, env = e.Name, e.ID, effectiveVaultEnvKey(e)
	}
	injectNote := ""
	if vaultAutoLoginEnabled(loadRawConfig()) {
		if gerr := a.grantVaultEnv(sessionID, name); gerr != nil {
			injectNote = "；自动注入失败: " + gerr.Error()
		} else {
			injectNote = fmt.Sprintf("；已注入本会话 Bash 环境变量 $%s", env)
		}
	} else {
		injectNote = "；未自动注入（可调用 use_vault_env 或开启自动登录）"
	}
	return fmt.Sprintf("已存入本机保险箱：name=%s id=%s url=%s envKey=%s。请改用【本机凭据：%s】引用，勿再复述明文%s。",
		name, id, url, env, name, injectNote), nil
}

func (a *App) AnswerVaultCollect(req protocol.AnswerVaultCollectRequest) error {
	if a == nil || a.vaultCollect == nil {
		return wireError(errors.New("缺密收密通道未就绪"))
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return wireError(errors.New("缺少请求 id"))
	}
	if strings.TrimSpace(req.Password) == "" {
		return wireError(errors.New("密码不能为空"))
	}
	a.vaultCollect.answer(id, vaultCollectAnswer{
		url: req.URL, username: req.Username, notes: req.Notes,
		envKey: req.EnvKey, name: req.Name, password: req.Password,
	})
	return nil
}

func (a *App) CancelVaultCollect(id string) error {
	if a == nil || a.vaultCollect == nil {
		return wireError(errors.New("缺密收密通道未就绪"))
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return wireError(errors.New("缺少请求 id"))
	}
	a.vaultCollect.cancel(id)
	return nil
}
