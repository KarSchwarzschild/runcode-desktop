package protocol

// 模型调用 offer_vault_save 后，宿主向用户确认是否写入本机保险箱。
// 与 askpass 同形：request → 前端弹窗 → Answer/Cancel；done 撤回未关弹窗。
// 请求里可带明文供确认 UI（按住窥视）；工具返回给模型的结果不得含明文。
// 一次提议 = 一条登录凭据（网站/服务器 + 用户名 + 密码 + 备注），不要拆成两次。

// EventVaultOfferRequest 是一次「提议存入保险箱」。
const EventVaultOfferRequest = "vault:offer_request"

// EventVaultOfferDone 撤回一次提议（已答、取消或超时）。
const EventVaultOfferDone = "vault:offer_done"

// VaultOfferRequest 发给前端的确认载荷（对齐设置页详情字段）。
type VaultOfferRequest struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	// Name 内部标识建议（UI 可不展示；服务端可再派生）。
	Name string `json:"name,omitempty"`
	// URL 网站或服务器地址。
	URL string `json:"url"`
	// Username 登录用户名（可空）。
	Username string `json:"username,omitempty"`
	// Notes 备注。
	Notes string `json:"notes,omitempty"`
	// Label 兼容旧字段；前端优先 Notes。
	Label string `json:"label,omitempty"`
	// AutoInject 表示用户确认保存后，本次操作会自动注入当前会话 Bash 环境。
	AutoInject bool `json:"autoInject"`
	// Secret 密码明文，仅供确认 UI 掩码/按住窥视；不得写入列表或工具结果。
	Secret string `json:"secret"`
}

// VaultOfferDone 撤回一次请求。
type VaultOfferDone struct {
	ID string `json:"id"`
}

// AnswerVaultOfferRequest 用户确认保存时带回的可编辑字段（密码明文仍以服务端 pending 为准）。
type AnswerVaultOfferRequest struct {
	ID       string `json:"id"`
	Name     string `json:"name,omitempty"`
	URL      string `json:"url"`
	Username string `json:"username,omitempty"`
	Notes    string `json:"notes,omitempty"`
	Label    string `json:"label,omitempty"`
}
