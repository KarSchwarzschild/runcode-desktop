package browserautotool

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestAllNamesAndOrder(t *testing.T) {
	tools := All(&FakeSession{})
	want := []string{NameNavigate, NameSnapshot, NameClick, NameType}
	if len(tools) != len(want) {
		t.Fatalf("len=%d want %d", len(tools), len(want))
	}
	for i, tl := range tools {
		if tl.Name() != want[i] {
			t.Fatalf("tool[%d]=%q want %q", i, tl.Name(), want[i])
		}
		if tl.IsConcurrencySafe() {
			t.Fatalf("%s must not be concurrency-safe", tl.Name())
		}
	}
}

func TestNavigateAllowsAnotherHTTPHost(t *testing.T) {
	fake := &FakeSession{}
	tl := navigateTool{sess: fake}
	raw, _ := json.Marshal(map[string]string{"url": "http://127.0.0.1:8766/"})
	res, err := tl.Run(context.Background(), raw, nil, nil)
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%#v", err, res)
	}
	if fake.NavigateCounts() != 1 {
		t.Fatalf("navigates=%d", fake.NavigateCounts())
	}
}

func TestNavigateRejectsInvalidURLWithoutCallingSession(t *testing.T) {
	fake := &FakeSession{}
	tl := navigateTool{sess: fake}
	raw, _ := json.Marshal(map[string]string{"url": "file:///C:/Windows"})
	res, err := tl.Run(context.Background(), raw, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatalf("want is_error result, got %#v", res)
	}
	if fake.NavigateCounts() != 0 {
		t.Fatalf("session.Navigate called %d times; URL gate must reject first", fake.NavigateCounts())
	}
}

func TestClickStaleSnapshot(t *testing.T) {
	fake := &FakeSession{}
	_, _ = fake.Navigate(context.Background(), "http://127.0.0.1:8765/form.html")
	_, _ = fake.Snapshot(context.Background(), 200)
	tl := clickTool{sess: fake}
	raw, _ := json.Marshal(map[string]string{"snapshotId": "snap_old", "ref": "e2"})
	res, err := tl.Run(context.Background(), raw, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !strings.Contains(res.Content[0].Text, "快照") {
		t.Fatalf("want stale error, got %#v", res)
	}
}

func TestTypeDoesNotEchoPlaintext(t *testing.T) {
	fake := &FakeSession{}
	_, _ = fake.Navigate(context.Background(), "http://127.0.0.1:8765/form.html")
	snap, _ := fake.Snapshot(context.Background(), 200)
	secret := "alice-secret-token"
	tl := typeTool{sess: fake}
	raw, _ := json.Marshal(map[string]any{
		"snapshotId": snap.SnapshotID,
		"ref":        "e1",
		"text":       secret,
		"clear":      true,
	})
	res, err := tl.Run(context.Background(), raw, nil, nil)
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%#v", err, res)
	}
	joined := ""
	for _, c := range res.Content {
		joined += c.Text
	}
	if strings.Contains(joined, secret) {
		t.Fatalf("result echoed plaintext: %q", joined)
	}
	if !strings.Contains(joined, "12") && !strings.Contains(joined, "字符") {
		// "alice-secret-token" is 18 runes
		t.Fatalf("expected char count in %q", joined)
	}
}

func TestTypeRejectsPasswordAndFile(t *testing.T) {
	fake := &FakeSession{}
	_, _ = fake.Navigate(context.Background(), "http://127.0.0.1:8765/form.html")
	snap, _ := fake.Snapshot(context.Background(), 200)
	tl := typeTool{sess: fake}
	for _, ref := range []string{"e3", "e4"} {
		raw, _ := json.Marshal(map[string]any{
			"snapshotId": snap.SnapshotID,
			"ref":        ref,
			"text":       "x",
		})
		// Password/file rejects before invalidating; re-snapshot if needed.
		if fake.refs == nil {
			snap, _ = fake.Snapshot(context.Background(), 200)
			raw, _ = json.Marshal(map[string]any{
				"snapshotId": snap.SnapshotID,
				"ref":        ref,
				"text":       "x",
			})
		}
		res, err := tl.Run(context.Background(), raw, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			t.Fatalf("ref=%s want error", ref)
		}
	}
}

func TestAllowURLAllowsArbitraryHTTPHosts(t *testing.T) {
	for _, rawURL := range []string{
		"http://127.0.0.1:8765/form.html",
		"http://127.0.0.1:8766/",
		"https://example.com/a",
		"https://internal.example/path",
	} {
		if err := AllowURL(rawURL); err != nil {
			t.Fatalf("AllowURL(%q): %v", rawURL, err)
		}
	}
}

func TestAllowURLRejectsNonHTTPAndUserinfo(t *testing.T) {
	for _, rawURL := range []string{
		"",
		"not-a-url",
		"file:///C:/Windows",
		"about:blank",
		"data:text/html,hello",
		"https://user:pass@example.com",
	} {
		if err := AllowURL(rawURL); err == nil {
			t.Fatalf("AllowURL(%q) unexpectedly succeeded", rawURL)
		}
	}
}
