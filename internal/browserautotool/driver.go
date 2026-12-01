package browserautotool

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// SidecarDirEnv overrides where server.mjs lives (frozen default: internal/browserautotool/sidecar).
const SidecarDirEnv = "RUNCODE_PW_SIDECAR_DIR"

// Driver is a Session backed by the Node Playwright sidecar (JSONL).
// Start is lazy on first Navigate/Snapshot.
type Driver struct {
	origin     string
	sidecarDir string
	nodeBin    string
	userData  string

	mu      sync.Mutex
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  *bufio.Scanner
	seq     atomic.Uint64
	pending map[string]chan driverReply
	readErr error
	started bool
	closed  bool
}

type driverReply struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result"`
	Error  *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// NewDriver builds a not-yet-started sidecar session.
func NewDriver(origin, sidecarDir, nodeBin, userData string) *Driver {
	return &Driver{
		origin:     origin,
		sidecarDir: sidecarDir,
		nodeBin:    nodeBin,
		userData:   userData,
		pending:    make(map[string]chan driverReply),
	}
}

// BoundOrigin implements Session.
func (d *Driver) BoundOrigin() string { return d.origin }

// Close implements Session (idempotent).
func (d *Driver) Close(ctx context.Context) error {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return nil
	}
	d.closed = true
	cmd := d.cmd
	stdin := d.stdin
	started := d.started
	d.mu.Unlock()

	if !started {
		return nil
	}
	// Best-effort shutdown op, then kill.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, _ = d.call(shutdownCtx, "shutdown", map[string]any{})
	if stdin != nil {
		_ = stdin.Close()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}
	d.mu.Lock()
	d.cmd = nil
	d.stdin = nil
	d.started = false
	d.mu.Unlock()
	return nil
}

func (d *Driver) Navigate(ctx context.Context, rawURL string) (NavigateResult, error) {
	if err := AllowURL(d.origin, rawURL); err != nil {
		return NavigateResult{}, err
	}
	raw, err := d.call(ctx, "navigate", map[string]any{"url": rawURL})
	if err != nil {
		return NavigateResult{}, err
	}
	var res struct {
		URL   string `json:"url"`
		Title string `json:"title"`
	}
	_ = json.Unmarshal(raw, &res)
	return NavigateResult{URL: res.URL, Title: res.Title}, nil
}

func (d *Driver) Snapshot(ctx context.Context, maxNodes int) (SnapshotResult, error) {
	args := map[string]any{}
	if maxNodes > 0 {
		args["maxNodes"] = maxNodes
	}
	raw, err := d.call(ctx, "snapshot", args)
	if err != nil {
		return SnapshotResult{}, err
	}
	var res struct {
		SnapshotID string `json:"snapshotId"`
		URL        string `json:"url"`
		Title      string `json:"title"`
		Truncated  bool   `json:"truncated"`
		BodyText   string `json:"bodyText"`
		Nodes      []struct {
			Ref     string `json:"ref"`
			Role    string `json:"role"`
			Name    string `json:"name"`
			Value   string `json:"value"`
			Enabled bool   `json:"enabled"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return SnapshotResult{}, coded(CodeInternal, err.Error())
	}
	out := SnapshotResult{
		SnapshotID: res.SnapshotID,
		URL:        res.URL,
		Title:      res.Title,
		Truncated:  res.Truncated,
		BodyText:   res.BodyText,
	}
	for _, n := range res.Nodes {
		out.Nodes = append(out.Nodes, SnapshotNode{
			Ref: n.Ref, Role: n.Role, Name: n.Name, Value: n.Value, Enabled: n.Enabled,
		})
	}
	return out, nil
}

func (d *Driver) Click(ctx context.Context, snapshotID, ref string) error {
	_, err := d.call(ctx, "click", map[string]any{"snapshotId": snapshotID, "ref": ref})
	return err
}

func (d *Driver) Type(ctx context.Context, snapshotID, ref, text string, clear bool) (TypeResult, error) {
	raw, err := d.call(ctx, "type", map[string]any{
		"snapshotId": snapshotID,
		"ref":        ref,
		"text":       text,
		"clear":      clear,
	})
	if err != nil {
		return TypeResult{}, err
	}
	var res struct {
		TypedChars int `json:"typedChars"`
	}
	_ = json.Unmarshal(raw, &res)
	if res.TypedChars == 0 && text != "" {
		res.TypedChars = utf8.RuneCountInString(text)
	}
	return TypeResult{TypedChars: res.TypedChars}, nil
}

func (d *Driver) call(ctx context.Context, op string, args map[string]any) (json.RawMessage, error) {
	if err := d.ensureStarted(ctx); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, coded(CodeCancelled, err.Error())
	}
	id := fmt.Sprintf("g%d", d.seq.Add(1))
	ch := make(chan driverReply, 1)
	d.mu.Lock()
	if d.closed || d.stdin == nil {
		d.mu.Unlock()
		return nil, coded(CodeInternal, "浏览器驱动已关闭")
	}
	d.pending[id] = ch
	line, _ := json.Marshal(map[string]any{"id": id, "op": op, "args": args})
	_, err := d.stdin.Write(append(line, '\n'))
	d.mu.Unlock()
	if err != nil {
		return nil, coded(CodeInternal, "写入 sidecar 失败："+err.Error())
	}
	select {
	case <-ctx.Done():
		d.mu.Lock()
		delete(d.pending, id)
		d.mu.Unlock()
		return nil, coded(CodeCancelled, ctx.Err().Error())
	case rep, ok := <-ch:
		if !ok {
			return nil, coded(CodeInternal, "sidecar 已退出")
		}
		if !rep.OK {
			code, msg := CodeInternal, "sidecar error"
			if rep.Error != nil {
				if rep.Error.Code != "" {
					code = rep.Error.Code
				}
				if rep.Error.Message != "" {
					msg = rep.Error.Message
				}
			}
			return nil, coded(code, msg)
		}
		return rep.Result, nil
	}
}

func (d *Driver) ensureStarted(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return coded(CodeInternal, "浏览器驱动已关闭")
	}
	if d.started {
		return d.readErr
	}
	dir := d.sidecarDir
	if dir == "" {
		var err error
		dir, err = ResolveSidecarDir()
		if err != nil {
			return coded(CodeDependency, err.Error())
		}
		d.sidecarDir = dir
	}
	script := filepath.Join(dir, "server.mjs")
	if _, err := os.Stat(script); err != nil {
		return coded(CodeDependency, "找不到 sidecar 脚本："+script)
	}
	if !sidecarHasPlaywright(dir) {
		return coded(CodeDependency, "sidecar 缺少 playwright 依赖（node_modules）。请重新用 scripts/build-desktop.sh 打包，或在该目录执行 npm ci："+dir)
	}
	node := d.nodeBin
	if node == "" {
		node = "node"
		if runtime.GOOS == "windows" {
			if p, err := exec.LookPath("node.exe"); err == nil {
				node = p
			} else if p, err := exec.LookPath("node"); err == nil {
				node = p
			}
		} else if p, err := exec.LookPath("node"); err == nil {
			node = p
		}
	}
	if _, err := exec.LookPath(node); err != nil && !filepath.IsAbs(node) {
		if _, err2 := os.Stat(node); err2 != nil {
			return coded(CodeDependency, "找不到 node（请先安装 Node 或设 PATH）："+err.Error())
		}
	}
	userData := d.userData
	if userData == "" {
		userData = filepath.Join(os.TempDir(), fmt.Sprintf("runcode-pw-%d", os.Getpid()))
	}
	_ = os.MkdirAll(userData, 0o700)

	cmd := exec.CommandContext(context.Background(), node, script)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"RUNCODE_PW_ORIGIN="+d.origin,
		"RUNCODE_PW_USER_DATA="+userData,
		"RUNCODE_PW_HEADLESS="+envOrHeadless(),
	)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return coded(CodeInternal, err.Error())
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return coded(CodeInternal, err.Error())
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return coded(CodeDependency, "启动 sidecar 失败："+err.Error())
	}
	d.cmd = cmd
	d.stdin = stdin
	d.stdout = bufio.NewScanner(stdout)
	// Large snapshot lines.
	buf := make([]byte, 0, 64*1024)
	d.stdout.Buffer(buf, 4*1024*1024)
	d.started = true

	readyCh := make(chan error, 1)
	go d.readLoop(readyCh)

	select {
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		return coded(CodeCancelled, ctx.Err().Error())
	case err := <-readyCh:
		if err != nil {
			_ = cmd.Process.Kill()
			d.started = false
			return err
		}
		return nil
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
		d.started = false
		return coded(CodeTimeout, "等待 sidecar ready 超时")
	}
}

func envOrHeadless() string {
	if v := os.Getenv("RUNCODE_PW_HEADLESS"); v != "" {
		return v
	}
	// Desktop interactive default: headed (0). Tests can set 1.
	return "0"
}

func (d *Driver) readLoop(readyCh chan<- error) {
	readySent := false
	sendReady := func(err error) {
		if !readySent {
			readySent = true
			readyCh <- err
		}
	}
	for d.stdout.Scan() {
		line := d.stdout.Bytes()
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(line, &probe); err != nil {
			continue
		}
		if typ, ok := probe["type"]; ok {
			var t string
			_ = json.Unmarshal(typ, &t)
			if t == "ready" {
				sendReady(nil)
				continue
			}
		}
		var env struct {
			ID string `json:"id"`
			driverReply
		}
		if err := json.Unmarshal(line, &env); err != nil {
			continue
		}
		if env.ID == "" {
			continue
		}
		d.mu.Lock()
		ch := d.pending[env.ID]
		delete(d.pending, env.ID)
		d.mu.Unlock()
		if ch != nil {
			ch <- env.driverReply
		}
	}
	err := d.stdout.Err()
	if err == nil {
		err = io.EOF
	}
	d.mu.Lock()
	d.readErr = coded(CodeInternal, "sidecar stdout 结束："+err.Error())
	for id, ch := range d.pending {
		close(ch)
		delete(d.pending, id)
	}
	d.mu.Unlock()
	sendReady(d.readErr)
}

// ResolveSidecarDir finds the frozen sidecar directory.
// Packaged installs put it at <exeDir>/sidecar (Windows INSTDIR, Linux
// /opt/apps/<name>/, macOS Contents/MacOS/) via build-desktop.sh + NSIS/nfpm.
// Env still overrides. Prefers a tree that already has node_modules/playwright.
func ResolveSidecarDir() (string, error) {
	if v := os.Getenv(SidecarDirEnv); v != "" {
		return filepath.Clean(v), nil
	}
	var candidates []string
	// Packaged EXE/app: sidecar is bundled next to the binary (Windows/Linux install
	// dir, macOS Contents/MacOS/). Check these before cwd walks so artifact launches work.
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(dir, "sidecar"),
			filepath.Join(dir, "browserautotool", "sidecar"),
		)
	}
	candidates = append(candidates, filepath.Join("internal", "browserautotool", "sidecar"))
	if wd, err := os.Getwd(); err == nil {
		dir := wd
		for i := 0; i < 8; i++ {
			candidates = append(candidates, filepath.Join(dir, "internal", "browserautotool", "sidecar"))
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	_, thisFile, _, _ := runtime.Caller(0)
	if thisFile != "" {
		candidates = append(candidates, filepath.Join(filepath.Dir(thisFile), "sidecar"))
	}
	var tried []string
	var scriptOnly string
	for _, c := range candidates {
		script := filepath.Join(c, "server.mjs")
		tried = append(tried, script)
		st, err := os.Stat(script)
		if err != nil || st.IsDir() {
			continue
		}
		if sidecarHasPlaywright(c) {
			return c, nil
		}
		if scriptOnly == "" {
			scriptOnly = c
		}
	}
	if scriptOnly != "" {
		return "", errors.New("已找到 sidecar 脚本但缺少 node_modules/playwright：" + scriptOnly + "（打包请用 scripts/build-desktop.sh；开发请在该目录 npm ci）")
	}
	return "", errors.New("无法定位 sidecar（安装包应含 <应用目录>/sidecar；也可设 RUNCODE_PW_SIDECAR_DIR）。已尝试：" + stringsJoin(tried, "; "))
}

func sidecarHasPlaywright(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "node_modules", "playwright"))
	return err == nil
}

func stringsJoin(a []string, sep string) string {
	if len(a) == 0 {
		return ""
	}
	out := a[0]
	for i := 1; i < len(a); i++ {
		out += sep + a[i]
	}
	return out
}
