package protocol

// 模型调用 use_vault_clipboard 后，宿主请用户确认是否把指定凭据复制到系统剪贴板。
// 请求载荷只有名称/备注，不含明文；明文只在 Go 侧解密后写入剪贴板。

// EventVaultUseRequest 是一次「用密：复制到剪贴板」确认。
const EventVaultUseRequest = "vault:use_request"

// EventVaultUseDone 撤回一次用密确认。
const EventVaultUseDone = "vault:use_done"

// VaultUseRequest 发给前端的确认载荷（无明文）。
type VaultUseRequest struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	Label     string `json:"label,omitempty"`
	Action    string `json:"action"` // 固定 "clipboard"
}

// VaultUseDone 撤回一次请求。
type VaultUseDone struct {
	ID string `json:"id"`
}
