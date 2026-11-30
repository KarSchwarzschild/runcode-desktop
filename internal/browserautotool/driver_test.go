package browserautotool

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDriverPilotLoop(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not in PATH")
	}
	dir, err := ResolveSidecarDir()
	if err != nil {
		t.Skip(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "node_modules", "playwright")); err != nil {
		t.Skip("playwright module not installed in sidecar")
	}

	t.Setenv("RUNCODE_PW_HEADLESS", "1")
	t.Setenv(SidecarDirEnv, dir)

	pilot := filepath.Join(dir, "pilot")
	secondary := servePilot(t, "127.0.0.1:0", pilot)
	defer secondary.Close()
	secondaryURL := "http://" + secondary.Addr().String()
	primary := servePilot(t, "127.0.0.1:0", pilot, secondaryURL+"/index.html")
	defer primary.Close()
	primaryURL := "http://" + primary.Addr().String()

	userData := t.TempDir()
	d := NewDriver(dir, "node", userData)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	defer func() { _ = d.Close(context.Background()) }()

	if _, err := d.Navigate(ctx, primaryURL+"/form.html"); err != nil {
		t.Fatal(err)
	}
	snap, err := d.Snapshot(ctx, 200)
	if err != nil {
		t.Fatal(err)
	}
	var nick, submit string
	for _, n := range snap.Nodes {
		if n.Role == "textbox" && (strings.Contains(n.Name, "昵称") || strings.Contains(n.Name, "nickname") || n.Name == "name") {
			nick = n.Ref
		}
		if n.Role == "button" && strings.Contains(n.Name, "提交") {
			submit = n.Ref
		}
	}
	if nick == "" || submit == "" {
		t.Fatalf("nodes=%v", snap.Nodes)
	}
	if _, err := d.Type(ctx, snap.SnapshotID, nick, "alice", true); err != nil {
		t.Fatal(err)
	}
	snap2, err := d.Snapshot(ctx, 200)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range snap2.Nodes {
		if n.Role == "button" && strings.Contains(n.Name, "提交") {
			submit = n.Ref
		}
	}
	if err := d.Click(ctx, snap2.SnapshotID, submit); err != nil {
		t.Fatal(err)
	}
	snap3, err := d.Snapshot(ctx, 200)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(snap3.BodyText, "已提交：alice") {
		t.Fatalf("body=%q", snap3.BodyText)
	}
	err = d.Click(ctx, snap2.SnapshotID, submit)
	if err == nil {
		t.Fatal("want STALE_REF")
	}
	if ce, ok := err.(*Error); !ok || ce.Code != CodeStaleRef {
		t.Fatalf("err=%v", err)
	}
	if _, err := d.Navigate(ctx, secondaryURL+"/"); err != nil {
		t.Fatalf("second HTTP origin: %v", err)
	}
	redirected, err := d.Navigate(ctx, primaryURL+"/redirect-to-secondary")
	if err != nil {
		t.Fatalf("cross-origin redirect: %v", err)
	}
	if !strings.HasPrefix(redirected.URL, secondaryURL+"/") {
		t.Fatalf("redirect URL = %q, want %s", redirected.URL, secondaryURL)
	}
	_, err = d.Navigate(ctx, "file:///C:/Windows")
	if err == nil {
		t.Fatal("want file URL denied")
	}
	if ce, ok := err.(*Error); !ok || ce.Code != CodeOriginDenied {
		t.Fatalf("err=%v", err)
	}
}

func servePilot(t *testing.T, addr, root string, redirectTo ...string) net.Listener {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Skipf("listen %s: %v", addr, err)
	}
	handler := http.Handler(http.FileServer(http.Dir(root)))
	if len(redirectTo) > 0 {
		handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/redirect-to-secondary" {
				http.Redirect(w, r, redirectTo[0], http.StatusFound)
				return
			}
			http.FileServer(http.Dir(root)).ServeHTTP(w, r)
		})
	}
	srv := &http.Server{Handler: handler}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })
	return ln
}
