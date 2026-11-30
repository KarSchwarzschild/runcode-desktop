package browserautotool

import (
	"context"
	"sync"
	"unicode/utf8"
)

// FakeSession is an in-memory Session for unit tests (no Chromium).
type FakeSession struct {
	Origin string

	mu         sync.Mutex
	navigates  int
	snapshotID string
	refs       map[string]SnapshotNode
	closed     bool
	lastURL    string
	lastTitle  string
	bodyText   string
}

// BoundOrigin implements Session.
func (f *FakeSession) BoundOrigin() string { return f.Origin }

// NavigateCounts returns how many times Navigate was called (after origin gate in tools).
func (f *FakeSession) NavigateCounts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.navigates
}

// Navigate implements Session.
func (f *FakeSession) Navigate(ctx context.Context, rawURL string) (NavigateResult, error) {
	if err := ctx.Err(); err != nil {
		return NavigateResult{}, coded(CodeCancelled, err.Error())
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return NavigateResult{}, coded(CodeInternal, "session closed")
	}
	f.navigates++
	f.snapshotID = ""
	f.refs = nil
	f.lastURL = rawURL
	f.lastTitle = "Pilot Form"
	f.bodyText = ""
	return NavigateResult{URL: rawURL, Title: f.lastTitle}, nil
}

// Snapshot implements Session.
func (f *FakeSession) Snapshot(ctx context.Context, maxNodes int) (SnapshotResult, error) {
	if err := ctx.Err(); err != nil {
		return SnapshotResult{}, coded(CodeCancelled, err.Error())
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return SnapshotResult{}, coded(CodeInternal, "session closed")
	}
	if maxNodes <= 0 {
		maxNodes = 200
	}
	f.snapshotID = "snap_fake_1"
	f.refs = map[string]SnapshotNode{
		"e1": {Ref: "e1", Role: "textbox", Name: "昵称", Enabled: true, Kind: "textbox"},
		"e2": {Ref: "e2", Role: "button", Name: "提交", Enabled: true, Kind: "button"},
		"e3": {Ref: "e3", Role: "textbox", Name: "密码", Enabled: true, Kind: "password"},
		"e4": {Ref: "e4", Role: "button", Name: "上传", Enabled: true, Kind: "file"},
	}
	nodes := []SnapshotNode{f.refs["e1"], f.refs["e2"], f.refs["e3"], f.refs["e4"]}
	if len(nodes) > maxNodes {
		nodes = nodes[:maxNodes]
	}
	return SnapshotResult{
		SnapshotID: f.snapshotID,
		URL:        f.lastURL,
		Title:      f.lastTitle,
		BodyText:   f.bodyText,
		Nodes:      nodes,
	}, nil
}

// Click implements Session.
func (f *FakeSession) Click(ctx context.Context, snapshotID, ref string) error {
	if err := ctx.Err(); err != nil {
		return coded(CodeCancelled, err.Error())
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if snapshotID == "" || snapshotID != f.snapshotID {
		return coded(CodeStaleRef, "引用只指向本实例当前快照；请先 browser_snapshot")
	}
	n, ok := f.refs[ref]
	if !ok {
		return coded(CodeNotFound, "当前快照不存在 ref="+ref)
	}
	if n.Kind == "password" || n.Kind == "file" {
		// Clicking file/password is still discouraged; type path is the main gate.
	}
	f.snapshotID = ""
	f.refs = nil
	if ref == "e2" {
		f.bodyText = "已提交：alice"
	}
	return nil
}

// Type implements Session.
func (f *FakeSession) Type(ctx context.Context, snapshotID, ref, text string, clear bool) (TypeResult, error) {
	if err := ctx.Err(); err != nil {
		return TypeResult{}, coded(CodeCancelled, err.Error())
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if snapshotID == "" || snapshotID != f.snapshotID {
		return TypeResult{}, coded(CodeStaleRef, "引用只指向本实例当前快照；请先 browser_snapshot")
	}
	n, ok := f.refs[ref]
	if !ok {
		return TypeResult{}, coded(CodeNotFound, "当前快照不存在 ref="+ref)
	}
	if n.Kind == "password" || n.Kind == "file" {
		return TypeResult{}, coded(CodeUnsupportedControl, "拒绝操作密码/文件控件；请用户手动处理，本轮停止自动操作")
	}
	if n.Role != "textbox" && n.Role != "searchbox" {
		return TypeResult{}, coded(CodeUnsupportedControl, "type 仅支持普通文本框，当前 role="+n.Role)
	}
	_ = clear
	f.snapshotID = ""
	f.refs = nil
	return TypeResult{TypedChars: utf8.RuneCountInString(text)}, nil
}

// Close implements Session.
func (f *FakeSession) Close(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closed = true
	f.snapshotID = ""
	f.refs = nil
	return nil
}
