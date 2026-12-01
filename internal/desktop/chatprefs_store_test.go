package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChatPrefCancelWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	store := newChatPrefsStore(filepath.Join(dir, chatPrefsFileName))
	// 「取消」= 前端不调 Save。后端侧：未调用 append 时文件不存在。
	if _, err := os.Stat(store.path); !os.IsNotExist(err) {
		t.Fatalf("expected no file before save, stat err=%v", err)
	}
	f, err := store.list()
	if err != nil {
		t.Fatal(err)
	}
	if f.PersonalizedEnabled || len(f.Entries) != 0 {
		t.Fatalf("empty list = %+v", f)
	}
	if _, err := os.Stat(store.path); !os.IsNotExist(err) {
		t.Fatal("list must not create the file")
	}
}

func TestChatPrefProjectIsolation(t *testing.T) {
	t.Parallel()
	store := newChatPrefsStore(filepath.Join(t.TempDir(), chatPrefsFileName))
	wsA := filepath.Join(t.TempDir(), "proj-a")
	wsB := filepath.Join(t.TempDir(), "proj-b")
	if err := os.MkdirAll(wsA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(wsB, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := store.appendEntry("周报先结论后风险", "project", wsA); err != nil {
		t.Fatal(err)
	}
	if _, err := store.appendEntry("仅 B 的偏好", "project", wsB); err != nil {
		t.Fatal(err)
	}
	if _, err := store.appendEntry("本机用户级偏好", "user", ""); err != nil {
		t.Fatal(err)
	}
	f, err := store.list()
	if err != nil {
		t.Fatal(err)
	}
	idA := normalizeProjectID(wsA)
	idB := normalizeProjectID(wsB)
	var forA, forB, user int
	for _, e := range f.Entries {
		switch {
		case e.Scope == "user":
			user++
		case e.ProjectID == idA:
			forA++
			if e.Text != "周报先结论后风险" {
				t.Fatalf("A entry text = %q", e.Text)
			}
		case e.ProjectID == idB:
			forB++
		default:
			t.Fatalf("unexpected entry: %+v", e)
		}
	}
	if forA != 1 || forB != 1 || user != 1 {
		t.Fatalf("counts A=%d B=%d user=%d entries=%+v", forA, forB, user, f.Entries)
	}
}

func TestChatPrefRejectsSensitive(t *testing.T) {
	t.Parallel()
	store := newChatPrefsStore(filepath.Join(t.TempDir(), chatPrefsFileName))
	cases := []string{
		"password: hunter2",
		"api_key=sk-abcdefghijklmnopqrstuvwxyz0123456789",
		"-----BEGIN PRIVATE KEY-----\nMIIE...",
		"token " + strings.Repeat("AbCdEfGhIj", 6),
	}
	for _, text := range cases {
		_, err := store.appendEntry(text, "user", "")
		if !errorsIs(err, errChatPrefSensitive) {
			t.Fatalf("text %q: err=%v, want sensitive", truncateForTest(text), err)
		}
		if err != nil && strings.Contains(err.Error(), "hunter2") {
			t.Fatal("error must not echo secret material")
		}
	}
	f, err := store.list()
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Entries) != 0 {
		t.Fatalf("rejected saves must write nothing: %+v", f.Entries)
	}
}

func TestChatPrefUpdateDeleteAndSwitch(t *testing.T) {
	t.Parallel()
	store := newChatPrefsStore(filepath.Join(t.TempDir(), chatPrefsFileName))
	rec, err := store.appendEntry("先写结论", "user", "")
	if err != nil {
		t.Fatal(err)
	}
	off := false
	updated, err := store.updateEntry(rec.ID, rec.Revision, "先写结论再列风险", &off)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Text != "先写结论再列风险" || updated.Enabled || updated.Revision != 2 {
		t.Fatalf("update = %+v", updated)
	}
	if _, err := store.updateEntry(rec.ID, 1, "stale", nil); !errorsIs(err, errChatPrefConflict) {
		t.Fatalf("stale revision err=%v", err)
	}
	f, err := store.setPersonalizedEnabled(true)
	if err != nil || !f.PersonalizedEnabled {
		t.Fatalf("enable = %+v %v", f, err)
	}
	if err := store.deleteEntry(updated.ID, updated.Revision); err != nil {
		t.Fatal(err)
	}
	f, err = store.list()
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Entries) != 0 || !f.PersonalizedEnabled {
		t.Fatalf("after delete = %+v", f)
	}
}

func TestChatPrefCorruptDoesNotOverwrite(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), chatPrefsFileName)
	if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	store := newChatPrefsStore(path)
	if _, err := store.list(); !errorsIs(err, errChatPrefCorrupt) {
		t.Fatalf("list corrupt: %v", err)
	}
	if _, err := store.appendEntry("x", "user", ""); !errorsIs(err, errChatPrefCorrupt) {
		t.Fatalf("append corrupt: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "{not-json" {
		t.Fatalf("corrupt file was overwritten: %q", raw)
	}
}

func errorsIs(err, target error) bool {
	return err != nil && (err == target || strings.Contains(err.Error(), target.Error()))
}

func truncateForTest(s string) string {
	if len(s) > 24 {
		return s[:24] + "…"
	}
	return s
}
