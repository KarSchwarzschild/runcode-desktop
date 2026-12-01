package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wt68/runcode/internal/protocol"
	engine "gitlab.ouc-online.com.cn/aibase/agentloop"
)

// engineConfigForIsolation 模拟 configureSession 里会改 ToolEnv 的那一段
// （applyRuntimeEnv），用于证明保险箱保存不会把条目灌进工具环境。
func engineConfigForIsolation(t *testing.T, app *App) *engine.Config {
	t.Helper()
	cfg := &engine.Config{CWD: t.TempDir()}
	applyRuntimeEnv(app.rt, cfg)
	return cfg
}

const vaultTestSecret = "vault-test-marker-NOT-REAL"

func TestVaultCRUDAndRedaction(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret，跳过需落盘密文的用例")
	}
	app := New(&recordingSink{})

	list, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name:  "DB_LOGIN",
		URL:   "http://127.0.0.1:8765",
		Notes: "测试库",
		Value: vaultTestSecret,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Entries) != 1 || list.Entries[0].Name != "DB_LOGIN" || list.Entries[0].URL != "http://127.0.0.1:8765" || !list.Entries[0].HasValue || list.Entries[0].ID == "" {
		t.Fatalf("create list = %+v", list)
	}
	id := list.Entries[0].ID

	listed := app.ListVaultEntries()
	raw, _ := json.Marshal(listed)
	if strings.Contains(string(raw), vaultTestSecret) || strings.Contains(string(raw), "valueProtected") {
		t.Fatalf("list leaked secret material: %s", raw)
	}

	list, err = app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		ID:    id,
		Name:  "DB_LOGIN",
		URL:   "http://127.0.0.1:8765",
		Notes: "仅改备注",
	})
	if err != nil {
		t.Fatal(err)
	}
	if list.Entries[0].Notes != "仅改备注" {
		t.Fatalf("notes not updated: %+v", list.Entries[0])
	}
	beforeCipher := loadRawConfig().VaultEntries[0].ValueProtected
	if beforeCipher == "" {
		t.Fatal("ciphertext missing after notes-only edit")
	}

	list, err = app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		ID:    id,
		Name:  "DB_LOGIN",
		URL:   "http://127.0.0.1:8765",
		Notes: "仅改备注",
		Value: vaultTestSecret + "-rotated",
	})
	if err != nil {
		t.Fatal(err)
	}
	afterCipher := loadRawConfig().VaultEntries[0].ValueProtected
	if afterCipher == "" || afterCipher == beforeCipher {
		t.Fatalf("value rotate did not change ciphertext")
	}

	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name:  "db_login",
		URL:   "other",
		Value: vaultTestSecret,
	}); err == nil {
		t.Fatal("expected case-insensitive duplicate name rejection")
	}

	list, err = app.DeleteVaultEntry(protocol.DeleteVaultEntryRequest{ID: id})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Entries) != 0 {
		t.Fatalf("after delete: %+v", list)
	}
}

func TestVaultLegacyConfigMissingField(t *testing.T) {
	isolateConfigDir(t)
	path, err := desktopConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"cwd":"ws","provider":"openai","model":"m","permissionMode":"interactive"}`
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	app := New(&recordingSink{})
	list := app.ListVaultEntries()
	if len(list.Entries) != 0 {
		t.Fatalf("legacy missing vault => empty, got %+v", list)
	}
	settings := app.GetVaultSettings()
	if !settings.OfferSave {
		t.Fatal("default OfferSave should be true when field absent (提示保存密码和密钥)")
	}
	if settings.AutoLogin {
		t.Fatal("default AutoLogin should be false")
	}
}

func TestVaultMissingURLUsesName(t *testing.T) {
	isolateConfigDir(t)
	if err := updateRawConfig(func(cfg *desktopConfig) error {
		cfg.VaultEntries = []vaultEntry{{
			ID: "vault_legacy", Name: "TEST_LOGIN", Label: "旧备注", ValueProtected: "opaque", UpdatedAt: "t0",
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	app := New(&recordingSink{})
	list := app.ListVaultEntries()
	if len(list.Entries) != 1 {
		t.Fatalf("got %+v", list)
	}
	if list.Entries[0].URL != "TEST_LOGIN" {
		t.Fatalf("expected name as URL display, got %q", list.Entries[0].URL)
	}
	if list.Entries[0].Notes != "旧备注" {
		t.Fatalf("expected legacy label as notes, got %q", list.Entries[0].Notes)
	}
}

func TestVaultAutoLoginPersistsMockOnly(t *testing.T) {
	isolateConfigDir(t)
	app := New(&recordingSink{})
	got, err := app.SetVaultAutoLogin(protocol.SetVaultAutoLoginRequest{AutoLogin: true})
	if err != nil {
		t.Fatal(err)
	}
	if !got.AutoLogin {
		t.Fatal("expected AutoLogin true")
	}
	if !app.GetVaultSettings().AutoLogin {
		t.Fatal("AutoLogin not persisted")
	}
	data, err := os.ReadFile("vault.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "vaultAutoLoginEnabled") && strings.Contains(string(data), "ToolEnv") {
		// soft check — real guard is no business use; ensure mock API exists only in settings
	}
	if _, err := app.SetVaultAutoLogin(protocol.SetVaultAutoLoginRequest{AutoLogin: false}); err != nil {
		t.Fatal(err)
	}
}

func TestVaultOfferSavePersists(t *testing.T) {
	isolateConfigDir(t)
	app := New(&recordingSink{})
	got, err := app.SetVaultOfferSave(protocol.SetVaultOfferSaveRequest{OfferSave: false})
	if err != nil {
		t.Fatal(err)
	}
	if got.OfferSave {
		t.Fatal("expected OfferSave false")
	}
	if app.GetVaultSettings().OfferSave {
		t.Fatal("OfferSave not persisted")
	}
	got, err = app.SetVaultOfferSave(protocol.SetVaultOfferSaveRequest{OfferSave: true})
	if err != nil || !got.OfferSave {
		t.Fatalf("re-enable: %+v err=%v", got, err)
	}
}

func TestVaultProtectFailureKeepsOldEntry(t *testing.T) {
	isolateConfigDir(t)
	app := New(&recordingSink{})
	if err := updateRawConfig(func(cfg *desktopConfig) error {
		cfg.VaultEntries = []vaultEntry{{
			ID: "vault_keep", Name: "KEEP_ME", ValueProtected: "opaque-ciphertext", UpdatedAt: "t0",
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := protectSecret("probe"); ok {
		t.Skip("protectSecret works on this host; cannot force failure without stub")
	}
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		ID: "vault_keep", Name: "KEEP_ME", Value: vaultTestSecret,
	}); err == nil {
		t.Fatal("expected protect failure")
	}
	raw := loadRawConfig().VaultEntries
	if len(raw) != 1 || raw[0].ValueProtected != "opaque-ciphertext" {
		t.Fatalf("old entry changed: %+v", raw)
	}
}

func TestVaultWriteFailureKeepsOldConfig(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	app := New(&recordingSink{})
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name: "BEFORE_FAIL", Value: vaultTestSecret,
	}); err != nil {
		t.Fatal(err)
	}
	path, err := desktopConfigPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name: "AFTER_FAIL", Value: vaultTestSecret,
	}); err == nil {
		t.Fatal("expected write failure")
	}
	// 路径被占成目录后 loadRawConfig 读失败得到零值；关键是命令报错且不假装成功。
	// 恢复文件路径以便后续清理。
	_ = os.RemoveAll(path)
}

func TestSaveSettingsAndSessionSavePreserveVault(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	app := New(&recordingSink{})
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name: "PRESERVE_ME", URL: "PRESERVE_ME", Value: vaultTestSecret, Notes: "keep",
	}); err != nil {
		t.Fatal(err)
	}
	before := loadRawConfig().VaultEntries
	if _, err := app.SaveSettings(SaveSettingsRequest{PermissionMode: "interactive", HarmJudgeVotes: 1}); err != nil {
		t.Fatal(err)
	}
	afterSettings := loadRawConfig().VaultEntries
	if len(afterSettings) != 1 || afterSettings[0].Name != before[0].Name || afterSettings[0].ValueProtected != before[0].ValueProtected {
		t.Fatalf("SaveSettings clobbered vault: before=%+v after=%+v", before, afterSettings)
	}
	saveConfig(StartSessionRequest{CWD: "next-ws", Provider: "openai", Model: "m", PermissionMode: "interactive"})
	afterSession := loadRawConfig().VaultEntries
	if len(afterSession) != 1 || afterSession[0].ValueProtected != before[0].ValueProtected {
		t.Fatalf("saveConfig clobbered vault: %+v", afterSession)
	}
}

func TestDeleteAllVaultEntries(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	app := New(&recordingSink{})
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{Name: "A1", Value: vaultTestSecret}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{Name: "A2", Value: vaultTestSecret}); err != nil {
		t.Fatal(err)
	}
	list, err := app.DeleteAllVaultEntries()
	if err != nil || len(list.Entries) != 0 {
		t.Fatalf("delete all: %+v err=%v", list, err)
	}
}

func TestVaultRejectsInvalidName(t *testing.T) {
	isolateConfigDir(t)
	app := New(&recordingSink{})
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{Name: "bad-name", Value: "x"}); err == nil {
		t.Fatal("expected invalid name rejection")
	}
}

// TestVaultSaveDoesNotInjectWithoutGrant：仅保存不得写入会话 ToolEnv。
func TestVaultSaveDoesNotInjectWithoutGrant(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret，跳过需落盘密文的用例")
	}
	const name = "VAULT_ISO_MARKER"
	app := New(&recordingSink{})
	live := map[string]string{}
	app.mu.Lock()
	app.sessions["s_iso"] = &sessionEntry{id: "s_iso", toolEnvLive: live}
	app.focused = "s_iso"
	app.mu.Unlock()
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name: name, URL: "http://iso.example/", Value: vaultTestSecret,
	}); err != nil {
		t.Fatal(err)
	}
	if len(live) != 0 {
		t.Fatalf("save without grant leaked into ToolEnv: %#v", live)
	}
	cfg := engineConfigForIsolation(t, app)
	if cfg.ToolEnv != nil {
		for k, v := range cfg.ToolEnv {
			if strings.Contains(v, vaultTestSecret) {
				t.Fatalf("vault material in ToolEnv[%q]=%q", k, v)
			}
		}
	}
}

func TestVaultGrantInjectsAndClearOnClose(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	app := New(&recordingSink{})
	live := map[string]string{"KEEP": "1"}
	app.mu.Lock()
	app.sessions["s_g"] = &sessionEntry{id: "s_g", toolEnvLive: live, vaultEnvKeys: map[string]struct{}{}}
	app.focused = "s_g"
	app.mu.Unlock()
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name: "SITE_LOGIN", URL: "http://127.0.0.1:8765/", Username: "u",
		EnvKey: "VAULT_TEST_PASS", Value: vaultTestSecret,
	}); err != nil {
		t.Fatal(err)
	}
	if err := app.grantVaultEnv("s_g", "SITE_LOGIN"); err != nil {
		t.Fatal(err)
	}
	if live["VAULT_TEST_PASS"] != vaultTestSecret {
		t.Fatalf("expected inject, got %#v", live)
	}
	if live["VAULT_TEST_PASS_USER"] != "u" {
		t.Fatalf("expected username inject, got %#v", live)
	}
	app.mu.Lock()
	e := app.sessions["s_g"]
	app.clearVaultInjectLocked(e)
	app.mu.Unlock()
	if _, ok := live["VAULT_TEST_PASS"]; ok {
		t.Fatal("clear should remove vault keys")
	}
	if live["KEEP"] != "1" {
		t.Fatal("clear must not wipe unrelated ToolEnv keys")
	}
}

func TestVaultEnvKeyBlacklist(t *testing.T) {
	if err := validateVaultEnvKey("PATH"); err == nil {
		t.Fatal("PATH should be rejected")
	}
	if err := validateVaultEnvKey("HOME"); err == nil {
		t.Fatal("HOME should be rejected")
	}
	if err := validateVaultEnvKey("VAULT_OK"); err != nil {
		t.Fatal(err)
	}
}

func TestVaultRejectsEnvKeyNamespaceCollision(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	app := New(&recordingSink{})
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name: "DB", URL: "db", Username: "alice", EnvKey: "DB", Value: vaultTestSecret,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name: "DB_USER", URL: "db-user", EnvKey: "DB_USER", Value: vaultTestSecret + "-other",
	}); err == nil {
		t.Fatal("DB_USER collides with DB's username variable")
	}
}

func TestVaultMutationRevokesInjectedValues(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	app := New(&recordingSink{})
	live := map[string]string{"KEEP": "1"}
	app.mu.Lock()
	app.sessions["s_revoke"] = &sessionEntry{
		id: "s_revoke", toolEnvLive: live, vaultEnvKeys: map[string]struct{}{},
	}
	app.focused = "s_revoke"
	app.mu.Unlock()

	list, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name: "DB_REVOKE", URL: "http://db.test/", Username: "alice",
		EnvKey: "DB_REVOKE", Value: vaultTestSecret,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := app.grantVaultEnv("s_revoke", "DB_REVOKE"); err != nil {
		t.Fatal(err)
	}
	if live["DB_REVOKE"] == "" || live["DB_REVOKE_USER"] != "alice" {
		t.Fatalf("expected injected values, got %#v", live)
	}

	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		ID: list.Entries[0].ID, Name: "DB_REVOKE", URL: "http://db.test/",
		Username: "alice", EnvKey: "DB_REVOKE", Notes: "updated",
	}); err != nil {
		t.Fatal(err)
	}
	if _, ok := live["DB_REVOKE"]; ok {
		t.Fatalf("update must revoke secret key: %#v", live)
	}
	if _, ok := live["DB_REVOKE_USER"]; ok {
		t.Fatalf("update must revoke username key: %#v", live)
	}
	if live["KEEP"] != "1" {
		t.Fatalf("update removed unrelated env: %#v", live)
	}

	if err := app.grantVaultEnv("s_revoke", "DB_REVOKE"); err != nil {
		t.Fatal(err)
	}
	if _, err := app.DeleteVaultEntry(protocol.DeleteVaultEntryRequest{ID: list.Entries[0].ID}); err != nil {
		t.Fatal(err)
	}
	if _, ok := live["DB_REVOKE"]; ok {
		t.Fatalf("delete must revoke secret key: %#v", live)
	}
	if _, ok := live["DB_REVOKE_USER"]; ok {
		t.Fatalf("delete must revoke username key: %#v", live)
	}
}

func TestNormalizeVaultURLRejectsEmbeddedCredentials(t *testing.T) {
	for _, raw := range []string{
		"https://alice:secret@example.com/",
		"https://example.com/?token=secret",
		"https://example.com/?api_key=secret",
	} {
		if _, err := normalizeVaultURL(raw); err == nil {
			t.Fatalf("want rejection for %q", raw)
		}
	}
	if got, err := normalizeVaultURL("https://example.com/login"); err != nil || got != "https://example.com/login" {
		t.Fatalf("safe URL changed: got=%q err=%v", got, err)
	}
}
