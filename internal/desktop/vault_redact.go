package desktop

import (
	"sort"
	"strings"

	"github.com/wt68/runcode/internal/vaulttool"
)

// vaultSystemPrompt 告诉模型如何收密 / 注入，并列出已登记名称（无值）。
func (a *App) vaultSystemPrompt() string {
	var b strings.Builder
	b.WriteString("## Local password vault (Bash server access)\n")
	b.WriteString("Credentials are for scripts that log into servers via Bash env vars.\n")
	b.WriteString("- If the user pasted a password in chat: call `")
	b.WriteString(vaulttool.Name)
	b.WriteString("` **once** with `url`, `username`, and `secret` (password only).\n")
	b.WriteString("- If a script needs a password but chat has none: call `")
	b.WriteString(vaulttool.CollectName)
	b.WriteString("` with `url` (and optional username). Never put the password in tool args.\n")
	b.WriteString("- To inject into this session's Bash environment: call `")
	b.WriteString(vaulttool.UseEnv)
	b.WriteString("` with `name` or `url` (user confirms). Then scripts read `$ENV_KEY`.\n")
	b.WriteString("- Fallback paste: `")
	b.WriteString(vaulttool.UseClipboard)
	b.WriteString("` copies to the OS clipboard after confirm.\n")
	b.WriteString("Never save username as `secret`. After save, refer to 【本机凭据：NAME】 and do not repeat plaintext.\n")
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
	type secretNames struct {
		value string
		names []string
	}
	bySecret := map[string]map[string]struct{}{}
	for _, e := range cfg.VaultEntries {
		if e.ValueProtected == "" || e.Name == "" {
			continue
		}
		plain, ok := unprotectSecret(e.ValueProtected)
		if !ok || plain == "" {
			continue
		}
		if bySecret[plain] == nil {
			bySecret[plain] = map[string]struct{}{}
		}
		bySecret[plain][e.Name] = struct{}{}
	}
	if len(bySecret) == 0 {
		return text
	}
	pairs := make([]secretNames, 0, len(bySecret))
	for value, nameSet := range bySecret {
		names := make([]string, 0, len(nameSet))
		for name := range nameSet {
			names = append(names, name)
		}
		sort.Strings(names)
		pairs = append(pairs, secretNames{value: value, names: names})
	}
	// Longer secrets first to avoid partial overlaps.
	sort.Slice(pairs, func(i, j int) bool { return len(pairs[i].value) > len(pairs[j].value) })
	replacements := make([]string, 0, len(pairs)*2)
	for _, p := range pairs {
		replacements = append(replacements, p.value, vaultRedactionMarker(p.names))
	}
	return strings.NewReplacer(replacements...).Replace(text)
}

func vaultRedactionMarker(names []string) string {
	names = append([]string(nil), names...)
	sort.Strings(names)
	if len(names) == 0 {
		return "【本机凭据】"
	}
	return "【本机凭据：" + strings.Join(names, " / ") + "】"
}
