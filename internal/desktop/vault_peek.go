package desktop

import (
	"errors"
	"strings"

	"github.com/wt68/runcode/internal/protocol"
)

// PeekVaultSecret 供设置页详情「窥视」已存密码；用户主动触发。
// 不注入 ToolEnv，不进入列表投影。
func (a *App) PeekVaultSecret(req protocol.PeekVaultSecretRequest) (protocol.PeekVaultSecretResult, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return protocol.PeekVaultSecretResult{}, wireError(errors.New("缺少条目 id"))
	}
	cfg := loadRawConfig()
	idx := findVaultByID(cfg.VaultEntries, id)
	if idx < 0 {
		return protocol.PeekVaultSecretResult{}, wireError(errors.New("保险箱条目不存在"))
	}
	plain, ok := unprotectSecret(cfg.VaultEntries[idx].ValueProtected)
	if !ok || plain == "" {
		return protocol.PeekVaultSecretResult{}, wireError(errors.New("无法读取已存密码"))
	}
	return protocol.PeekVaultSecretResult{Value: plain}, nil
}
