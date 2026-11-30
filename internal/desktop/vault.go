package desktop

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/wt68/runcode/internal/protocol"
)

// 密码保险箱：用户级本机凭据存储。
//
// 密文只属于本机配置；列表只返回元数据。未提供新值表示保留旧密文，不表示清空。
// 系统无法保护新值或配置写入失败时，保留旧条目并报错；不得降级为明文保存。
//
// 保存 ≠ 授权任何工具读取，也不写入 Config.ToolEnv。
// 「自动登录」开关仅为 mock，不在此包驱动任何登录/填充。

const (
	vaultNameMaxLen  = 64
	vaultURLMaxLen   = 500
	vaultNotesMaxLen = 200
	vaultUserMaxLen  = 200
)

var vaultNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

func vaultOfferSaveEnabled(cfg desktopConfig) bool {
	// 设置页「提示保存密码和密钥」：nil → 默认开启。
	if cfg.VaultOfferSave == nil {
		return true
	}
	return *cfg.VaultOfferSave
}

func vaultAutoLoginEnabled(cfg desktopConfig) bool {
	if cfg.VaultAutoLogin == nil {
		return false
	}
	return *cfg.VaultAutoLogin
}

func vaultEntryNotes(e vaultEntry) string {
	if strings.TrimSpace(e.Notes) != "" {
		return e.Notes
	}
	return e.Label
}

func vaultEntryURL(e vaultEntry) string {
	if u := strings.TrimSpace(e.URL); u != "" {
		return u
	}
	return e.Name
}

func vaultEntryView(e vaultEntry) protocol.VaultEntryView {
	return protocol.VaultEntryView{
		ID:        e.ID,
		Name:      e.Name,
		URL:       vaultEntryURL(e),
		Username:  e.Username,
		Notes:     vaultEntryNotes(e),
		UpdatedAt: e.UpdatedAt,
		HasValue:  e.ValueProtected != "",
	}
}

func projectVaultList(entries []vaultEntry) protocol.VaultList {
	out := make([]protocol.VaultEntryView, 0, len(entries))
	for _, e := range entries {
		out = append(out, vaultEntryView(e))
	}
	return protocol.VaultList{Entries: out}
}

func validateVaultName(name string) error {
	if name == "" {
		return errors.New("凭据名称不能为空")
	}
	if len(name) > vaultNameMaxLen || !vaultNameRE.MatchString(name) {
		return errors.New("凭据名称须为字母/下划线开头的标识符（最多 64 字符，仅字母数字下划线）")
	}
	return nil
}

func normalizeVaultURL(url string) (string, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return "", errors.New("网站或服务器地址不能为空")
	}
	if utf8.RuneCountInString(url) > vaultURLMaxLen {
		return "", fmt.Errorf("地址最多 %d 个字符", vaultURLMaxLen)
	}
	return url, nil
}

func normalizeVaultNotes(notes string) (string, error) {
	if utf8.RuneCountInString(notes) > vaultNotesMaxLen {
		return "", fmt.Errorf("备注最多 %d 个字符", vaultNotesMaxLen)
	}
	return notes, nil
}

func normalizeVaultUsername(user string) (string, error) {
	if utf8.RuneCountInString(user) > vaultUserMaxLen {
		return "", fmt.Errorf("用户名最多 %d 个字符", vaultUserMaxLen)
	}
	return user, nil
}

// deriveVaultName 从 URL 生成 shell 安全标识符；冲突时由调用方加后缀。
func deriveVaultName(url string) string {
	s := strings.TrimSpace(url)
	s = strings.TrimPrefix(s, "https://")
	s = strings.TrimPrefix(s, "http://")
	var b strings.Builder
	b.WriteString("site_")
	for _, r := range s {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	for strings.Contains(out, "__") {
		out = strings.ReplaceAll(out, "__", "_")
	}
	out = strings.Trim(out, "_")
	if out == "" || out == "site" {
		out = "site_entry"
	}
	if !strings.HasPrefix(out, "site") {
		out = "site_" + out
	}
	if len(out) > vaultNameMaxLen {
		out = out[:vaultNameMaxLen]
	}
	if !vaultNameRE.MatchString(out) {
		out = "site_entry"
	}
	return out
}

func uniqueVaultName(entries []vaultEntry, base, skipID string) string {
	name := base
	for n := 2; findVaultByNameCI(entries, name, skipID) >= 0; n++ {
		suffix := fmt.Sprintf("_%d", n)
		trim := vaultNameMaxLen - len(suffix)
		if trim < 1 {
			trim = 1
		}
		root := base
		if len(root) > trim {
			root = root[:trim]
		}
		name = root + suffix
	}
	return name
}

func findVaultByID(entries []vaultEntry, id string) int {
	for i, e := range entries {
		if e.ID == id {
			return i
		}
	}
	return -1
}

func findVaultByNameCI(entries []vaultEntry, name string, skipID string) int {
	want := strings.ToLower(name)
	for i, e := range entries {
		if skipID != "" && e.ID == skipID {
			continue
		}
		if strings.ToLower(e.Name) == want {
			return i
		}
	}
	return -1
}

// ListVaultEntries 返回保险箱元数据列表（无明文、无密文）。
func (a *App) ListVaultEntries() protocol.VaultList {
	return projectVaultList(loadRawConfig().VaultEntries)
}

// GetVaultSettings 返回提示保存 / 自动登录（mock）与本机凭据存储状态。
func (a *App) GetVaultSettings() protocol.VaultSettingsView {
	cfg := loadRawConfig()
	return protocol.VaultSettingsView{
		OfferSave:     vaultOfferSaveEnabled(cfg),
		AutoLogin:     vaultAutoLoginEnabled(cfg),
		SecretStorage: a.SecretStorageStatus(),
	}
}

// SetVaultOfferSave 写入「提示保存密码和密钥」开关。
func (a *App) SetVaultOfferSave(req protocol.SetVaultOfferSaveRequest) (protocol.VaultSettingsView, error) {
	v := req.OfferSave
	if err := updateRawConfig(func(cfg *desktopConfig) error {
		cfg.VaultOfferSave = &v
		return nil
	}); err != nil {
		return protocol.VaultSettingsView{}, wireError(fmt.Errorf("保存保险箱设置失败: %w", err))
	}
	return a.GetVaultSettings(), nil
}

// SetVaultAutoLogin 写入「自动登录」mock 开关；不驱动任何真实登录。
func (a *App) SetVaultAutoLogin(req protocol.SetVaultAutoLoginRequest) (protocol.VaultSettingsView, error) {
	v := req.AutoLogin
	if err := updateRawConfig(func(cfg *desktopConfig) error {
		cfg.VaultAutoLogin = &v
		return nil
	}); err != nil {
		return protocol.VaultSettingsView{}, wireError(fmt.Errorf("保存保险箱设置失败: %w", err))
	}
	return a.GetVaultSettings(), nil
}

// SaveVaultEntry 新建或更新一条保险箱记录，返回最新列表。
func (a *App) SaveVaultEntry(req protocol.SaveVaultEntryRequest) (protocol.VaultList, error) {
	req.ID = strings.TrimSpace(req.ID)
	req.Name = strings.TrimSpace(req.Name)
	req.URL = strings.TrimSpace(req.URL)
	req.Username = strings.TrimSpace(req.Username)
	notes := strings.TrimSpace(req.Notes)
	if notes == "" {
		notes = strings.TrimSpace(req.Label)
	}
	// 工具路径可能只给 name：无 URL 时用 name 展示。
	if req.URL == "" && req.Name != "" {
		req.URL = req.Name
	}
	url, err := normalizeVaultURL(req.URL)
	if err != nil {
		return protocol.VaultList{}, wireError(err)
	}
	notes, err = normalizeVaultNotes(notes)
	if err != nil {
		return protocol.VaultList{}, wireError(err)
	}
	username, err := normalizeVaultUsername(req.Username)
	if err != nil {
		return protocol.VaultList{}, wireError(err)
	}

	var list protocol.VaultList
	err = updateRawConfig(func(cfg *desktopConfig) error {
		idx := -1
		if req.ID != "" {
			idx = findVaultByID(cfg.VaultEntries, req.ID)
			if idx < 0 {
				return fmt.Errorf("保险箱条目不存在")
			}
		}

		name := req.Name
		if name == "" {
			if idx >= 0 {
				name = cfg.VaultEntries[idx].Name
			} else {
				name = uniqueVaultName(cfg.VaultEntries, deriveVaultName(url), "")
			}
		}
		if err := validateVaultName(name); err != nil {
			return err
		}
		if findVaultByNameCI(cfg.VaultEntries, name, req.ID) >= 0 {
			return fmt.Errorf("凭据名称已存在: %s", name)
		}

		entry := vaultEntry{
			Name:     name,
			URL:      url,
			Username: username,
			Notes:    notes,
			Label:    "", // 新写入不再用 label
		}
		if idx >= 0 {
			entry.ID = cfg.VaultEntries[idx].ID
			entry.ValueProtected = cfg.VaultEntries[idx].ValueProtected
		} else {
			entry.ID = "vault_" + randomID()
		}

		switch {
		case req.Value != "":
			protected, ok := protectSecret(req.Value)
			if !ok {
				return errors.New("当前系统无法安全保存凭据，请配置系统凭据存储后重试")
			}
			entry.ValueProtected = protected
		case idx < 0:
			return errors.New("新建密码时必须提供密码或密钥")
		case entry.ValueProtected == "":
			return errors.New("该条目没有已保存的密钥，请提供新值")
		}

		entry.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		if idx >= 0 {
			cfg.VaultEntries[idx] = entry
		} else {
			cfg.VaultEntries = append(cfg.VaultEntries, entry)
		}
		list = projectVaultList(cfg.VaultEntries)
		return nil
	})
	if err != nil {
		return protocol.VaultList{}, wireError(err)
	}
	return list, nil
}

// DeleteVaultEntry 按 id 删除一条。
func (a *App) DeleteVaultEntry(req protocol.DeleteVaultEntryRequest) (protocol.VaultList, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return protocol.VaultList{}, wireError(errors.New("缺少条目 id"))
	}
	var list protocol.VaultList
	err := updateRawConfig(func(cfg *desktopConfig) error {
		idx := findVaultByID(cfg.VaultEntries, id)
		if idx < 0 {
			return fmt.Errorf("保险箱条目不存在")
		}
		cfg.VaultEntries = append(cfg.VaultEntries[:idx], cfg.VaultEntries[idx+1:]...)
		list = projectVaultList(cfg.VaultEntries)
		return nil
	})
	if err != nil {
		return protocol.VaultList{}, wireError(err)
	}
	return list, nil
}

// DeleteAllVaultEntries 清空全部保险箱条目（设置页「删除全部」）。
func (a *App) DeleteAllVaultEntries() (protocol.VaultList, error) {
	var list protocol.VaultList
	if err := updateRawConfig(func(cfg *desktopConfig) error {
		cfg.VaultEntries = nil
		list = projectVaultList(nil)
		return nil
	}); err != nil {
		return protocol.VaultList{}, wireError(fmt.Errorf("清空保险箱失败: %w", err))
	}
	return list, nil
}
