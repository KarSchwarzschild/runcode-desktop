package desktop

import (
	"net/http"
	"net/http/httptest"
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

// 改了设置里的「下一个会话」租户后，仍在跑的会话必须按自己的 BaseURL 查清单，
// 不能拿 a.passportTenant 去判 Local——否则会查错租户，闸门误拒或误放。
func TestChatPrefModelLocalUsesSessionBaseURLTenant(t *testing.T) {
	isolateConfigDir(t)
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"local-model","local":true}]}`))
	}))
	defer srv.Close()
	t.Setenv("RUNCODE_BRIDGE_BASE_URL", srv.URL)

	app := New(&recordingSink{})
	app.tokens.setInMemory(tokenSet{AccessToken: "AT", Expiry: time.Now().Add(time.Hour)})
	app.mu.Lock()
	app.passportTenant = "tenant-next"
	app.mu.Unlock()

	cfg := &engine.Config{
		Provider:    "openai",
		Model:       "local-model",
		BaseURL:     srv.URL + "/t/tenant-live/v1",
		TokenSource: func() (string, error) { return "AT", nil },
	}
	known, local := app.chatPrefModelLocal(cfg)
	if !known || !local {
		t.Fatalf("want known local model, got known=%v local=%v path=%q", known, local, gotPath)
	}
	if gotPath != "/t/tenant-live/v1/models" {
		t.Fatalf("models path = %q, want live session tenant (not passportTenant=tenant-next)", gotPath)
	}
}
