package protocol

// 模型调用 offer_vault_save 后，宿主向用户确认是否写入本机保险箱。
// 与 askpass 同形：request → 前端弹窗 → Answer/Cancel；done 撤回未关弹窗。
// 请求里可带明文供确认 UI（按住窥视）；工具返回给模型的结果不得含明文。

// EventVaultOfferRequest 是一次「提议存入保险箱」。
const EventVaultOfferRequest = "vault:offer_request"

// EventVaultOfferDone 撤回一次提议（已答、取消或超时）。
const EventVaultOfferDone = "vault:offer_done"

// VaultOfferRequest 发给前端的确认载荷。
type VaultOfferRequest struct {
	ID        string `json:"id"`
	SessionID string `json:"sessionId"`
	// Name 是模型建议的凭据名（用户可改）。
	Name string `json:"name"`
	// Label 是可选备注建议。
	Label string `json:"label,omitempty"`
	// Secret 仅供确认 UI 掩码/按住窥视；不得写入列表或工具结果。
	Secret string `json:"secret"`
}

// VaultOfferDone 撤回一次请求。
type VaultOfferDone struct {
	ID string `json:"id"`
}

// AnswerVaultOfferRequest 用户确认保存时带回的可编辑字段（明文仍以服务端 pending 为准）。
type AnswerVaultOfferRequest struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Label string `json:"label,omitempty"`
}
