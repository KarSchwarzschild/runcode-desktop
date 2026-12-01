package protocol

// ChatPrefScope 是「我的聊天偏好」的作用域。
// project = 仅当前工作区；user = 本机所有项目（仍是本机用户目录，不是平台账号级）。
type ChatPrefScope string

const (
	ChatPrefScopeProject ChatPrefScope = "project"
	ChatPrefScopeUser    ChatPrefScope = "user"
)

// ChatPrefEntry 是一条用户确认过的聊天偏好。
//
// 只保留管理与装载所需字段：不存原句副本、附件、助手回复或向量。
// SourceSessionID / SourceQuestionID 仅在保存校验时使用，持久化后可空（首期可不回写来源）。
type ChatPrefEntry struct {
	ID        string        `json:"id"`
	Text      string        `json:"text"`
	Scope     ChatPrefScope `json:"scope"`
	ProjectID string        `json:"projectId,omitempty"`
	Enabled   bool          `json:"enabled"`
	Revision  int           `json:"revision"`
	UpdatedAt string        `json:"updatedAt"`
}

// ChatPrefsView 是记忆页与装载侧共用的列表视图。
type ChatPrefsView struct {
	PersonalizedEnabled bool            `json:"personalizedEnabled"`
	Entries             []ChatPrefEntry `json:"entries"`
}

// SaveChatPrefRequest 从一条已落盘的本人提问确认保存偏好。
//
// SessionID + QuestionID 绑定来源；Workspace 是弹窗打开时锁定的工作区规范化路径——
// 保存时必须与来源会话 CWD 一致，防止切到项目 B 后把 A 的条写成 B。
type SaveChatPrefRequest struct {
	SessionID  string        `json:"sessionId"`
	QuestionID string        `json:"questionId"`
	Workspace  string        `json:"workspace"`
	Text       string        `json:"text"`
	Scope      ChatPrefScope `json:"scope"`
}

// UpdateChatPrefRequest 按 ID + 修订号更新一条偏好（冲突时拒绝覆盖）。
type UpdateChatPrefRequest struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
	Text     string `json:"text,omitempty"`
	Enabled  *bool  `json:"enabled,omitempty"`
}

// DeleteChatPrefRequest 按 ID + 修订号删除。
type DeleteChatPrefRequest struct {
	ID       string `json:"id"`
	Revision int    `json:"revision"`
}
