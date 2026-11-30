package desktop

import (
	"sort"
	"strings"

	"github.com/wt68/runcode/internal/vaulttool"
)

// vaultSystemPrompt 告诉模型如何提议保存，并列出已登记名称（无值）。
func (a *App) vaultSystemPrompt() string {
	var b strings.Builder
	b.WriteString("## Local password vault\n")
	b.WriteString("Users may paste a site URL, username, and password. ")
	b.WriteString("If long-term storage would help, call `")
	b.WriteString(vaulttool.Name)
	b.WriteString("` **once** with `url`, `username`, and `secret` (the password only). ")
	b.WriteString("Never save the username as `secret`, and never make two calls to store username and password separately. ")
	b.WriteString("`secret` must be an exact substring of a recent user message. ")
	b.WriteString("The user confirms in the app. After success, refer to 【本机凭据：NAME】 and do not repeat plaintext. ")
	b.WriteString("Saving does **not** inject environment variables.\n")
	b.WriteString("To let the user paste a saved secret themselves, call `")
	b.WriteString(vaulttool.UseClipboard)
	b.WriteString("` with only the credential `name`. That copies to the system clipboard after user confirm; you never see the plaintext. ")
	b.WriteString("There is no shell/ToolEnv injection and no automatic login.\n")
	names := a.vaultEntryNames()
	if len(names) == 0 {
		b.WriteString("Currently registered credentials: (none).\n")
		return b.String()
	}
	b.WriteString("Currently registered credentials (names only): ")
	b.WriteString(strings.Join(names, ", "))
	b.WriteString(".\n")
	return b.String()
}

func (a *App) vaultEntryNames() []string {
	list := a.ListVaultEntries()
	out := make([]string, 0, len(list.Entries))
	for _, e := range list.Entries {
		if e.Name != "" {
			out = append(out, e.Name)
		}
	}
	sort.Strings(out)
	return out
}

// redactVaultSecretsInText replaces known vault plaintexts with 【本机凭据：NAME】.
// Used on subsequent user sends so the model does not see secrets again after save.
func (a *App) redactVaultSecretsInText(text string) string {
	if text == "" || a == nil {
		return text
	}
	cfg := loadRawConfig()
	type pair struct {
		name  string
		value string
	}
	var pairs []pair
	for _, e := range cfg.VaultEntries {
		if e.ValueProtected == "" || e.Name == "" {
			continue
		}
		plain, ok := unprotectSecret(e.ValueProtected)
		if !ok || plain == "" {
			continue
		}
		pairs = append(pairs, pair{name: e.Name, value: plain})
	}
	if len(pairs) == 0 {
		return text
	}
	// Longer secrets first to avoid partial overlaps.
	sort.Slice(pairs, func(i, j int) bool { return len(pairs[i].value) > len(pairs[j].value) })
	out := text
	for _, p := range pairs {
		if !strings.Contains(out, p.value) {
			continue
		}
		marker := "【本机凭据：" + p.name + "】"
		out = strings.ReplaceAll(out, p.value, marker)
	}
	return out
}
