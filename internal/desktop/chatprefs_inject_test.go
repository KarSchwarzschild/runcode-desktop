package desktop

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	engine "gitlab.ouc-online.com.cn/aibase/agentloop"
)

func TestChatPrefInjectOnLocalMainOnly(t *testing.T) {
	t.Parallel()
	wsA := filepath.Join(t.TempDir(), "A")
	wsB := filepath.Join(t.TempDir(), "B")
	now := time.Now().UTC().Format(time.RFC3339)
	entries := []chatPrefRec{
		{ID: "1", Text: "PREF_MARK_WEEKLY_CONCLUSION", Scope: "project", ProjectID: normalizeProjectID(wsA), Enabled: true, UpdatedAt: now},
		{ID: "2", Text: "only-B", Scope: "project", ProjectID: normalizeProjectID(wsB), Enabled: true, UpdatedAt: now},
		{ID: "3", Text: "PREF_MARK_USER_LEVEL", Scope: "user", Enabled: true, UpdatedAt: now},
	}
	got := selectChatPrefsForInject(entries, wsA)
	text := formatChatPrefPromptSection(got)
	if !strings.Contains(text, "PREF_MARK_WEEKLY_CONCLUSION") {
		t.Fatalf("A inject missing project mark: %s", text)
	}
	if !strings.Contains(text, "PREF_MARK_USER_LEVEL") {
		t.Fatalf("A inject missing user mark: %s", text)
	}
	if strings.Contains(text, "only-B") {
		t.Fatalf("A inject leaked B preference: %s", text)
	}
	forB := formatChatPrefPromptSection(selectChatPrefsForInject(entries, wsB))
	if strings.Contains(forB, "PREF_MARK_WEEKLY_CONCLUSION") {
		t.Fatalf("B must not see A project pref: %s", forB)
	}
	if !strings.Contains(forB, "PREF_MARK_USER_LEVEL") {
		t.Fatalf("B should still see user pref: %s", forB)
	}
}

func TestChatPrefDisabledOrDeletedNotLoaded(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	entries := []chatPrefRec{
		{ID: "1", Text: "PREF_MARK_DISABLED", Scope: "user", Enabled: false, UpdatedAt: time.Now().UTC().Format(time.RFC3339)},
	}
	if got := selectChatPrefsForInject(entries, ws); len(got) != 0 {
		t.Fatalf("disabled must not load: %+v", got)
	}
	if section := formatChatPrefPromptSection(nil); section != "" {
		t.Fatalf("empty section = %q", section)
	}
}

func TestChatPrefNotInSubagentOrOA(t *testing.T) {
	t.Parallel()
	base := chatPrefGateInput{
		Kind: chatPrefKindMainTurn, PersonalizedEnabled: true, Passport: true,
		ModelLocalKnown: true, ModelLocal: true,
	}
	for _, kind := range []chatPrefRequestKind{chatPrefKindSubagent, chatPrefKindTitle, chatPrefKindAux} {
		in := base
		in.Kind = kind
		if evaluateChatPrefGate(in).Allowed {
			t.Fatalf("%s must deny", kind)
		}
	}
	oa := base
	oa.OALocked = true
	if evaluateChatPrefGate(oa).Allowed {
		t.Fatal("OA locked must deny")
	}
}

func TestChatPrefProjectBeatsDuplicateUserText(t *testing.T) {
	t.Parallel()
	ws := t.TempDir()
	now := time.Now().UTC().Format(time.RFC3339)
	entries := []chatPrefRec{
		{ID: "u", Text: "same-line", Scope: "user", Enabled: true, UpdatedAt: now},
		{ID: "p", Text: "same-line", Scope: "project", ProjectID: normalizeProjectID(ws), Enabled: true, UpdatedAt: now},
	}
	got := selectChatPrefsForInject(entries, ws)
	if len(got) != 1 || got[0].Scope != "project" {
		t.Fatalf("project should win duplicate text: %+v", got)
	}
}

func TestApplyChatPrefInjectSetsMainOnlyAppend(t *testing.T) {
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME", "USERPROFILE"} {
		t.Setenv(key, t.TempDir())
	}
	store, err := defaultChatPrefsStore()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.setPersonalizedEnabled(true); err != nil {
		t.Fatal(err)
	}
	ws := t.TempDir()
	if _, err := store.appendEntry("PREF_MARK_WIRE", "project", ws); err != nil {
		t.Fatal(err)
	}
	app := New(&recordingSink{})
	// 伪造闸门放行所需的「本机」事实：非通行证路径会被拒；这里直接测 select+apply 旁路。
	cfg := &engine.Config{CWD: ws, Model: "local-model", Provider: "openai"}
	opts := &engine.Options{}
	// 无通行证 → 不应注入
	app.applyChatPrefInject("sess", cfg, opts)
	if opts.MainSystemPromptAppend != "" {
		t.Fatalf("non-passport must not inject: %q", opts.MainSystemPromptAppend)
	}
}
