package desktop

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestChatPrefSaveRequiresQuestionBinding(t *testing.T) {
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME", "USERPROFILE"} {
		t.Setenv(key, t.TempDir())
	}
	app := New(&recordingSink{})
	defer closeAllSessions(t, app)

	_, err := app.SaveChatPref(SaveChatPrefRequest{
		SessionID: "", QuestionID: "q1", Workspace: t.TempDir(), Text: "周报先结论", Scope: "project",
	})
	if err == nil || !strings.Contains(err.Error(), "绑定") {
		t.Fatalf("empty session: %v", err)
	}

	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer model.Close()
	ws := t.TempDir()
	info, err := app.StartSession(StartSessionRequest{
		CWD: ws, Provider: "openai", Model: "chatpref-fixture", BaseURL: model.URL + "/v1", APIKey: "synthetic", PermissionMode: "safe",
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = app.SaveChatPref(SaveChatPrefRequest{
		SessionID: info.SessionID, QuestionID: "missing-question", Workspace: ws, Text: "周报先结论", Scope: "project",
	})
	if err == nil || !strings.Contains(err.Error(), "提问") {
		t.Fatalf("missing question: %v", err)
	}
}

func TestChatPrefSaveHonorsLockedWorkspace(t *testing.T) {
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME", "USERPROFILE"} {
		t.Setenv(key, t.TempDir())
	}
	sink := &recordingSink{}
	app := New(sink)
	defer closeAllSessions(t, app)

	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"))
	}))
	defer model.Close()
	wsA := t.TempDir()
	wsB := t.TempDir()
	info, err := app.StartSession(StartSessionRequest{
		CWD: wsA, Provider: "openai", Model: "chatpref-fixture", BaseURL: model.URL + "/v1", APIKey: "synthetic", PermissionMode: "safe",
	})
	if err != nil {
		t.Fatal(err)
	}
	q, err := app.SubmitQuestion(SubmitQuestionRequest{SessionID: info.SessionID, Text: "以后写周报先结论再列风险"})
	if err != nil || q.QuestionID == "" {
		t.Fatalf("submit: %+v %v", q, err)
	}
	waitForTurns(t, sink, 1, time.Now().Add(10*time.Second))

	_, err = app.SaveChatPref(SaveChatPrefRequest{
		SessionID: info.SessionID, QuestionID: q.QuestionID, Workspace: wsB, Text: "周报先结论后风险", Scope: "project",
	})
	if err == nil || !strings.Contains(err.Error(), "工作区") {
		t.Fatalf("mismatched workspace should fail: %v", err)
	}

	entry, err := app.SaveChatPref(SaveChatPrefRequest{
		SessionID: info.SessionID, QuestionID: q.QuestionID, Workspace: wsA, Text: "周报先结论后风险", Scope: "project",
	})
	if err != nil {
		t.Fatal(err)
	}
	if entry.Text != "周报先结论后风险" || entry.Scope != "project" || entry.ProjectID != normalizeProjectID(wsA) {
		t.Fatalf("entry = %+v", entry)
	}
	view, err := app.ListChatPrefs()
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Entries) != 1 || view.PersonalizedEnabled {
		t.Fatalf("view = %+v", view)
	}
	// 旧代理记忆文件不应被创建或改写。
	if _, err := os.Stat(filepath.Join(wsA, ".runcode", "memory.md")); err == nil {
		t.Fatal("must not write engine project memory.md")
	}
}

func closeAllSessions(t *testing.T, app *App) {
	t.Helper()
	for _, id := range app.mgr.List() {
		_ = app.CloseSession(id)
	}
}
