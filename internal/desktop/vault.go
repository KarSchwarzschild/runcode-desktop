package desktop

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/wt68/runcode/internal/protocol"
)

// 密码保险箱：用户级本机凭据存储。
//
// 密文只属于本机配置；列表只返回元数据。未提供新值表示保留旧密文，不表示清空。
// 系统无法保护新值或配置写入失败时，保留旧条目并报错；不得降级为明文保存。
//
// 本期（P0）保存 ≠ 授权任何工具读取，也不写入 Config.ToolEnv。

const (
	vaultNameMaxLen  = 64
	vaultLabelMaxLen = 200
)

var vaultNameRE = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

func vaultOfferSaveEnabled(cfg desktopConfig) bool {
	// P1：发送前启发式默认关闭；主路径改为模型调用 offer_vault_save。
	if cfg.VaultOfferSave == nil {
		return false
	}
	return *cfg.VaultOfferSave
}

func vaultEntryView(e vaultEntry) protocol.VaultEntryView {
	return protocol.VaultEntryView{
		ID:        e.ID,
		Name:      e.Name,
		Label:     e.Label,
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

func normalizeVaultLabel(label string) (string, error) {
	if utf8.RuneCountInString(label) > vaultLabelMaxLen {
		return "", fmt.Errorf("备注最多 %d 个字符", vaultLabelMaxLen)
	}
	return label, nil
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

// GetVaultSettings 返回提示保存开关与本机凭据存储状态。
func (a *App) GetVaultSettings() protocol.VaultSettingsView {
	cfg := loadRawConfig()
	return protocol.VaultSettingsView{
		OfferSave:     vaultOfferSaveEnabled(cfg),
		SecretStorage: a.SecretStorageStatus(),
	}
}

// SetVaultOfferSave 写入「提示保存密码」开关。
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

// SaveVaultEntry 新建或更新一条保险箱记录，返回最新列表。
func (a *App) SaveVaultEntry(req protocol.SaveVaultEntryRequest) (protocol.VaultList, error) {
	req.ID = strings.TrimSpace(req.ID)
	req.Name = strings.TrimSpace(req.Name)
	// 值不作 trim：空格可能是密码的一部分。
	label, err := normalizeVaultLabel(req.Label)
	if err != nil {
		return protocol.VaultList{}, wireError(err)
	}
	if err := validateVaultName(req.Name); err != nil {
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
		if findVaultByNameCI(cfg.VaultEntries, req.Name, req.ID) >= 0 {
			return fmt.Errorf("凭据名称已存在: %s", req.Name)
		}

		entry := vaultEntry{
			Name:  req.Name,
			Label: label,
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
				// 系统无法保护新值：保留旧条目并报错；不得降级为明文保存。
				return errors.New("当前系统无法安全保存凭据，请配置系统凭据存储后重试")
			}
			entry.ValueProtected = protected
		case idx < 0:
			return errors.New("新建凭据时必须提供密码或密钥")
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
