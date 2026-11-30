package protocol

// VaultEntryView 是保险箱条目的公开投影。
//
// 密文只属于本机配置；列表只返回元数据。从未把 value / valueProtected 放进本结构。
type VaultEntryView struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Label     string `json:"label,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	HasValue  bool   `json:"hasValue"`
}

// VaultList 是 ListVaultEntries 的返回值。
type VaultList struct {
	Entries []VaultEntryView `json:"entries"`
}

// VaultSettingsView 是保险箱设置 Tab 的只读视图（无条目密文）。
type VaultSettingsView struct {
	// OfferSave 为真时，Composer 发送前检测到疑似密钥会弹窗提示保存。
	OfferSave     bool          `json:"offerSave"`
	SecretStorage SecretStorage `json:"secretStorage"`
}

// SaveVaultEntryRequest 新建或更新一条保险箱记录。
//
// Id 为空表示新建；非空表示编辑该 id。
// Value 为空且为编辑时表示保留旧密文，不表示清空。
// 新建时 Value 必填。
type SaveVaultEntryRequest struct {
	ID    string `json:"id,omitempty"`
	Name  string `json:"name"`
	Label string `json:"label,omitempty"`
	Value string `json:"value,omitempty"`
}

// DeleteVaultEntryRequest 按 id 删除一条。
type DeleteVaultEntryRequest struct {
	ID string `json:"id"`
}

// SetVaultOfferSaveRequest 写入「提示保存密码」开关。
type SetVaultOfferSaveRequest struct {
	OfferSave bool `json:"offerSave"`
}
