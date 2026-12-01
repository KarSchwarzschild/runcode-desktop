package protocol

// 模型调用 collect_vault_secret：对话里没有密码时，请用户在弹窗中输入并入库。
// 密码只来自弹窗；工具入参不得带 secret；结果不得含明文。

// EventVaultCollectRequest 是一次「缺密收密」。
const EventVaultCollectRequest = "vault:collect_request"

// EventVaultCollectDone 撤回一次收密请求。
const EventVaultCollectDone = "vault:collect_done"

// VaultCollectRequest 发给前端的表单初值（无密码）。
type VaultCollectRequest struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	URL       string `json:"url"`
	Username  string `json:"username,omitempty"`
	Notes     string `json:"notes,omitempty"`
	EnvKey    string `json:"envKey,omitempty"`
	Reason    string `json:"reason,omitempty"`
	// AutoInject 表示确认保存后，本次操作会自动注入当前会话 Bash 环境。
	AutoInject bool `json:"autoInject"`
}

// VaultCollectDone 撤回一次请求。
type VaultCollectDone struct {
	ID string `json:"id"`
}

// AnswerVaultCollectRequest 用户确认收密；Password 仅用于本次写入，不落事件日志。
type AnswerVaultCollectRequest struct {
	ID       string `json:"id"`
	URL      string `json:"url"`
	Username string `json:"username,omitempty"`
	Notes    string `json:"notes,omitempty"`
	EnvKey   string `json:"envKey,omitempty"`
	Name     string `json:"name,omitempty"`
	Password string `json:"password"`
}
