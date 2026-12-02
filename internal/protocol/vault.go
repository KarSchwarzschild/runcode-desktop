package protocol

// VaultEntryView 是保险箱条目的公开投影。
//
// 密文只属于本机配置；列表只返回元数据。从未把 value / valueProtected 放进本结构。
// 无 URL 时 Url 填 Name（展示用），Name 仍供脱敏标记与工具引用。
type VaultEntryView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	URL       string `json:"url"`
	Username  string `json:"username,omitempty"`
	Notes     string `json:"notes,omitempty"`
	EnvKey    string `json:"envKey,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	HasValue  bool   `json:"hasValue"`
}

// VaultList 是 ListVaultEntries 的返回值。
type VaultList struct {
	Entries []VaultEntryView `json:"entries"`
}

// VaultSettingsView 是保险箱设置 Tab 的只读视图（无条目密文）。
type VaultSettingsView struct {
	// OfferSave（文案：提示保存密码和密钥）为真时允许 offer_vault_save 弹窗；
	// 不再控制 Composer 发送前启发式（该路径已删除）。
	OfferSave bool `json:"offerSave"`
	// AutoLogin：保存成功后自动把该条注入本会话 Bash 环境变量。
	AutoLogin     bool          `json:"autoLogin"`
	SecretStorage SecretStorage `json:"secretStorage"`
}

// SaveVaultEntryRequest 新建或更新一条保险箱记录。
//
// Id 为空表示新建；非空表示编辑该 id。
// Value 为空且为编辑时表示保留旧密文，不表示清空。
// 新建时 Value 必填。
// Url 必填（展示用）；Name 可空，由服务端从 Url 派生。
type SaveVaultEntryRequest struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	URL      string `json:"url"`
	Username string `json:"username,omitempty"`
	Notes    string `json:"notes,omitempty"`
	EnvKey   string `json:"envKey,omitempty"`
	// Label 兼容旧客户端；非空且 Notes 空时当作 Notes。
	Label string `json:"label,omitempty"`
	Value string `json:"value,omitempty"`
}

// DeleteVaultEntryRequest 按 id 删除一条。
type DeleteVaultEntryRequest struct {
	ID string `json:"id"`
}

// SetVaultOfferSaveRequest 写入「提示保存密码和密钥」开关。
type SetVaultOfferSaveRequest struct {
	OfferSave bool `json:"offerSave"`
}

// SetVaultAutoLoginRequest 写入「保存后自动注入本会话」：保存后是否自动注入本会话 Bash env。
type SetVaultAutoLoginRequest struct {
	AutoLogin bool `json:"autoLogin"`
}

// PeekVaultSecretRequest 曾用于设置详情窥视已存密码；产品已取消预览，宿主一律拒绝。
type PeekVaultSecretRequest struct {
	ID string `json:"id"`
}

// PeekVaultSecretResult 仅含一次窥视明文；不得进入列表或日志。
type PeekVaultSecretResult struct {
	Value string `json:"value"`
}
