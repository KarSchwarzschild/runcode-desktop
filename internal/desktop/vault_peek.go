package desktop

import (
	"errors"

	"github.com/wt68/runcode/internal/protocol"
)

// PeekVaultSecret 曾用于设置页「按住查看」已存密码。
// 产品已取消明文预览：命令保留以免协议漂移，调用一律拒绝且不解密。
func (a *App) PeekVaultSecret(_ protocol.PeekVaultSecretRequest) (protocol.PeekVaultSecretResult, error) {
	return protocol.PeekVaultSecretResult{}, wireError(errors.New("不支持预览已存密码"))
}
