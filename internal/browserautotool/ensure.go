package browserautotool

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"gitlab.ouc-online.com.cn/aibase/agentloop/executil"
)

// Hooks for tests. Production leaves them nil so real helpers run.
var (
	sidecarInstallDirForTest func() (string, error)
	npmInstallForTest        func(context.Context, string) error
	resolveExistingForTest   func() (string, error)
)

var ensureMu sync.Mutex

// EnsureSidecar returns a directory that contains server.mjs and
// node_modules/playwright, provisioning under the user config tree when the
// packaged EXE-adjacent sidecar is absent or incomplete.
func EnsureSidecar(ctx context.Context) (string, error) {
	ensureMu.Lock()
	defer ensureMu.Unlock()

	if dir, err := resolveExisting(); err == nil && sidecarReady(dir) {
		return dir, nil
	} else if err == nil && dir != "" {
		// Scripts present but deps missing — try in-place npm when writable.
		if dirWritable(dir) {
			if err := runNPMInstall(ctx, dir); err == nil && sidecarReady(dir) {
				return dir, nil
			}
		}
	}

	installDir, err := sidecarInstallDir()
	if err != nil {
		return "", coded(CodeDependency, "无法确定 sidecar 安装目录："+err.Error())
	}
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		return "", coded(CodeDependency, "创建 sidecar 安装目录失败："+err.Error())
	}
	if err := materializeSidecar(installDir); err != nil {
		return "", coded(CodeDependency, "写出 sidecar 脚本失败："+err.Error())
	}
	if !sidecarReady(installDir) {
		if err := runNPMInstall(ctx, installDir); err != nil {
			return "", err
		}
	}
	if !sidecarReady(installDir) {
		return "", coded(CodeDependency, "sidecar 自动配置后仍缺少 playwright 模块："+installDir)
	}
	return installDir, nil
}

func resolveExisting() (string, error) {
	if resolveExistingForTest != nil {
		return resolveExistingForTest()
	}
	return ResolveSidecarDir()
}

func sidecarInstallDir() (string, error) {
	if sidecarInstallDirForTest != nil {
		return sidecarInstallDirForTest()
	}
	return DefaultSidecarInstallDir()
}

// DefaultSidecarInstallDir is <UserConfigDir>/runcode/browser-sidecar.
// Writable for any user; survives moving/copying only the EXE.
func DefaultSidecarInstallDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		return "", fmt.Errorf("UserConfigDir: %w", err)
	}
	return filepath.Join(base, "runcode", "browser-sidecar"), nil
}

func sidecarReady(dir string) bool {
	if dir == "" {
		return false
	}
	if st, err := os.Stat(filepath.Join(dir, "server.mjs")); err != nil || st.IsDir() {
		return false
	}
	module := filepath.Join(dir, "node_modules", "playwright")
	if st, err := os.Stat(filepath.Join(module, "package.json")); err != nil || st.IsDir() {
		return false
	}
	entry := filepath.Join(module, "index.mjs")
	if st, err := os.Stat(entry); err != nil || st.IsDir() {
		entry = filepath.Join(module, "index.js")
		if st, err := os.Stat(entry); err != nil || st.IsDir() {
			return false
		}
	}
	if st, err := os.Stat(filepath.Join(dir, "node_modules", "playwright-core", "package.json")); err != nil || st.IsDir() {
		return false
	}
	return true
}

func dirWritable(dir string) bool {
	probe := filepath.Join(dir, ".runcode-write-probe")
	if err := os.WriteFile(probe, []byte("1"), 0o600); err != nil {
		return false
	}
	_ = os.Remove(probe)
	return true
}

func materializeSidecar(dir string) error {
	for _, name := range []string{"server.mjs", "package.json", "package-lock.json"} {
		data, err := fs.ReadFile(sidecarEmbed, "sidecar/"+name)
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, name)
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func runNPMInstall(ctx context.Context, dir string) error {
	if npmInstallForTest != nil {
		return npmInstallForTest(ctx, dir)
	}
	return npmCI(ctx, dir)
}

func npmCI(ctx context.Context, dir string) error {
	node, err := ResolveNodeBin("")
	if err != nil {
		return coded(CodeDependency, "自动配置 sidecar 需要 Node.js："+err.Error())
	}
	npm, err := resolveNPM(node)
	if err != nil {
		return coded(CodeDependency, "找不到 npm："+err.Error())
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, npm, "ci", "--omit=dev")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		// Prefer the same mirror already baked into package-lock.json when possible.
		"NPM_CONFIG_FETCH_TIMEOUT=120000",
		"NPM_CONFIG_FETCH_RETRIES=3",
	)
	executil.HideConsoleWindow(cmd)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := string(out)
		if len(msg) > 800 {
			msg = msg[len(msg)-800:]
		}
		return coded(CodeDependency, fmt.Sprintf("自动安装 sidecar 依赖失败（npm ci）：%v；输出尾部：%s", err, msg))
	}
	return nil
}

// ResolveNodeBin finds a node executable for the sidecar process.
func ResolveNodeBin(explicit string) (string, error) {
	if explicit != "" {
		if st, err := os.Stat(explicit); err == nil && !st.IsDir() {
			return explicit, nil
		}
		if p, err := exec.LookPath(explicit); err == nil {
			return p, nil
		}
	}
	candidates := []string{"node"}
	if runtime.GOOS == "windows" {
		candidates = []string{"node.exe", "node"}
	}
	for _, name := range candidates {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}
	for _, p := range extraNodeCandidates() {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p, nil
		}
	}
	return "", fmt.Errorf("PATH 与常见安装位置均未找到 node；请安装 Node.js ≥20，或在设置页安装 Node 运行时")
}

func resolveNPM(nodeBin string) (string, error) {
	dir := filepath.Dir(nodeBin)
	if runtime.GOOS == "windows" {
		for _, name := range []string{"npm.cmd", "npm.exe", "npm"} {
			p := filepath.Join(dir, name)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
		if p, err := exec.LookPath("npm.cmd"); err == nil {
			return p, nil
		}
	}
	if p, err := exec.LookPath("npm"); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("与 node 同目录或 PATH 中无 npm")
}

func extraNodeCandidates() []string {
	var out []string
	if runtime.GOOS == "windows" {
		out = append(out,
			filepath.Join(os.Getenv("ProgramFiles"), "nodejs", "node.exe"),
			filepath.Join(os.Getenv("ProgramFiles(x86)"), "nodejs", "node.exe"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "nodejs", "node.exe"),
		)
	}
	// Managed runtime packs from the desktop installer.
	for _, baseFn := range []func() (string, error){os.UserCacheDir, os.UserConfigDir} {
		base, err := baseFn()
		if err != nil || base == "" {
			continue
		}
		root := filepath.Join(base, "runcode", "runtimes", "node")
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d == nil {
				return nil
			}
			name := d.Name()
			if runtime.GOOS == "windows" {
				if name == "node.exe" {
					out = append(out, path)
					return fs.SkipDir
				}
			} else if name == "node" && !d.IsDir() {
				out = append(out, path)
				return fs.SkipDir
			}
			return nil
		})
	}
	return out
}
