package browserautotool

import (
	"context"
	"errors"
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

func TestDriverCloseLetsSidecarShutdown(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not in PATH")
	}
	dir := t.TempDir()
	writePlaywrightModule(t, dir)
	server := `import { createInterface } from "node:readline";
import { writeFileSync } from "node:fs";

process.stdout.write(JSON.stringify({ type: "ready", protocolVersion: 1 }) + "\n");
const rl = createInterface({ input: process.stdin, crlfDelay: Infinity });
rl.on("line", (line) => {
  const msg = JSON.parse(line);
  if (msg.op === "navigate") {
    process.stdout.write(JSON.stringify({ id: msg.id, ok: true, result: { url: msg.args.url, title: "fake" } }) + "\n");
    return;
  }
  if (msg.op === "shutdown") {
    writeFileSync(process.env.RUNCODE_TEST_SHUTDOWN_MARKER, "shutdown");
    process.stdout.write(JSON.stringify({ id: msg.id, ok: true, result: { closed: true } }) + "\n");
    setTimeout(() => process.exit(0), 10);
  }
});
`
	if err := os.WriteFile(filepath.Join(dir, "server.mjs"), []byte(server), 0o644); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "shutdown.marker")
	t.Setenv("RUNCODE_TEST_SHUTDOWN_MARKER", marker)

	d := NewDriver(dir, "node", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := d.Navigate(ctx, "http://example.com/"); err != nil {
		t.Fatalf("Navigate: %v", err)
	}
	if err := d.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("sidecar did not receive shutdown: %v", err)
	}
	if err := d.Close(ctx); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestDriverStartupFailureReapsOldReader(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node not in PATH")
	}
	dir := t.TempDir()
	writePlaywrightModule(t, dir)
	server := `import { spawn } from "node:child_process";
import { createInterface } from "node:readline";
import { readFileSync, writeFileSync } from "node:fs";

const launchFile = process.env.RUNCODE_TEST_LAUNCH_FILE;
let launch = 0;
try { launch = Number(readFileSync(launchFile, "utf8")); } catch {}
writeFileSync(launchFile, String(launch + 1));

if (launch === 0) {
  // This child inherits the sidecar stdout pipe. Killing only the parent leaves
  // the old reader blocked until the child exits.
  spawn(process.execPath, ["-e", "setTimeout(() => process.exit(0), 1500)"], {
    stdio: ["ignore", "inherit", "inherit"],
  });
  setInterval(() => {}, 1000);
} else {
  process.stdout.write(JSON.stringify({ type: "ready", protocolVersion: 1 }) + "\n");
  const rl = createInterface({ input: process.stdin, crlfDelay: Infinity });
  rl.on("line", (line) => {
    const msg = JSON.parse(line);
    if (msg.op === "navigate") {
      process.stdout.write(JSON.stringify({ id: msg.id, ok: true, result: { url: msg.args.url, title: "ok" } }) + "\n");
    } else if (msg.op === "shutdown") {
      process.stdout.write(JSON.stringify({ id: msg.id, ok: true, result: { closed: true } }) + "\n");
      setTimeout(() => process.exit(0), 10);
    }
  });
}
`
	if err := os.WriteFile(filepath.Join(dir, "server.mjs"), []byte(server), 0o644); err != nil {
		t.Fatal(err)
	}
	launchFile := filepath.Join(t.TempDir(), "launches")
	t.Setenv("RUNCODE_TEST_LAUNCH_FILE", launchFile)

	prevTimeout := sidecarReadyTimeout
	sidecarReadyTimeout = time.Second
	t.Cleanup(func() { sidecarReadyTimeout = prevTimeout })

	d := NewDriver(dir, "node", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := d.Navigate(ctx, "http://example.com/first"); err == nil {
		t.Fatal("first startup should time out")
	}

	// Without process-tree cleanup, the inherited pipe stays open long enough
	// for the second sidecar to start and then receive the old reader's error.
	time.Sleep(1700 * time.Millisecond)
	if _, err := d.Navigate(ctx, "http://example.com/second"); err != nil {
		t.Fatalf("second startup after timeout: %v", err)
	}
	if _, err := d.Navigate(ctx, "http://example.com/third"); err != nil {
		t.Fatalf("old reader contaminated replacement: %v", err)
	}
	if err := d.Close(ctx); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func TestDriverEnsureStartedRejectsClosing(t *testing.T) {
	d := NewDriver(t.TempDir(), "node", t.TempDir())
	d.mu.Lock()
	d.closing = true
	d.mu.Unlock()

	err := d.ensureStarted(context.Background())
	var ce *Error
	if !errors.As(err, &ce) || ce.Code != CodeInternal {
		t.Fatalf("ensureStarted while closing = %v, want INTERNAL", err)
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
