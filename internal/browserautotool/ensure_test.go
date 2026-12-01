package browserautotool

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func writePlaywrightModule(t *testing.T, dir string) {
	t.Helper()
	module := filepath.Join(dir, "node_modules", "playwright")
	if err := os.MkdirAll(module, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		"package.json": `{"name":"playwright"}`,
		"index.mjs":    "export {};\n",
	} {
		if err := os.WriteFile(filepath.Join(module, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	core := filepath.Join(dir, "node_modules", "playwright-core")
	if err := os.MkdirAll(core, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(core, "package.json"), []byte(`{"name":"playwright-core"}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSidecarReadyRequiresScriptAndPlaywright(t *testing.T) {
	dir := t.TempDir()
	if sidecarReady(dir) {
		t.Fatal("empty dir should not be ready")
	}
	if err := os.WriteFile(filepath.Join(dir, "server.mjs"), []byte("//x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if sidecarReady(dir) {
		t.Fatal("script alone should not be ready")
	}
	if err := os.MkdirAll(filepath.Join(dir, "node_modules", "playwright"), 0o755); err != nil {
		t.Fatal(err)
	}
	if sidecarReady(dir) {
		t.Fatal("empty playwright module should not be ready")
	}
	writePlaywrightModule(t, dir)
	if !sidecarReady(dir) {
		t.Fatal("script + playwright package should be ready")
	}
}

func TestMaterializeSidecarWritesEmbeddedAssets(t *testing.T) {
	dir := t.TempDir()
	if err := materializeSidecar(dir); err != nil {
		t.Fatalf("materializeSidecar: %v", err)
	}
	for _, name := range []string{"server.mjs", "package.json", "package-lock.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
}

func TestEnsureSidecarProvisionsWhenMissing(t *testing.T) {
	prevInstall := sidecarInstallDirForTest
	prevNPM := npmInstallForTest
	prevResolve := resolveExistingForTest
	t.Cleanup(func() {
		sidecarInstallDirForTest = prevInstall
		npmInstallForTest = prevNPM
		resolveExistingForTest = prevResolve
	})

	install := t.TempDir()
	sidecarInstallDirForTest = func() (string, error) { return install, nil }
	resolveExistingForTest = func() (string, error) {
		return "", coded(CodeDependency, "none")
	}
	npmCalls := 0
	npmInstallForTest = func(ctx context.Context, dir string) error {
		npmCalls++
		if dir != install {
			t.Fatalf("npm dir = %q, want %q", dir, install)
		}
		writePlaywrightModule(t, dir)
		return nil
	}

	got, err := EnsureSidecar(context.Background())
	if err != nil {
		t.Fatalf("EnsureSidecar: %v", err)
	}
	if got != install {
		t.Fatalf("dir = %q, want %q", got, install)
	}
	if npmCalls != 1 {
		t.Fatalf("npmCalls = %d, want 1", npmCalls)
	}
	if !sidecarReady(got) {
		t.Fatal("provisioned sidecar not ready")
	}
	// Second call should reuse without npm.
	got2, err := EnsureSidecar(context.Background())
	if err != nil || got2 != install || npmCalls != 1 {
		t.Fatalf("reuse: got=%q err=%v npmCalls=%d", got2, err, npmCalls)
	}
}

func TestEnsureSidecarReusesExistingReadyDir(t *testing.T) {
	prevInstall := sidecarInstallDirForTest
	prevNPM := npmInstallForTest
	prevResolve := resolveExistingForTest
	t.Cleanup(func() {
		sidecarInstallDirForTest = prevInstall
		npmInstallForTest = prevNPM
		resolveExistingForTest = prevResolve
	})

	existing := t.TempDir()
	if err := os.WriteFile(filepath.Join(existing, "server.mjs"), []byte("//"), 0o644); err != nil {
		t.Fatal(err)
	}
	writePlaywrightModule(t, existing)
	resolveExistingForTest = func() (string, error) { return existing, nil }
	npmInstallForTest = func(context.Context, string) error {
		t.Fatal("npm should not run when existing ready")
		return nil
	}
	sidecarInstallDirForTest = func() (string, error) {
		t.Fatal("install dir should not be used")
		return "", nil
	}

	got, err := EnsureSidecar(context.Background())
	if err != nil || got != existing {
		t.Fatalf("got=%q err=%v", got, err)
	}
}

func TestEnsureSidecarDirRepairsIncompleteDirectory(t *testing.T) {
	prevNPM := npmInstallForTest
	prevResolve := resolveExistingForTest
	t.Cleanup(func() {
		npmInstallForTest = prevNPM
		resolveExistingForTest = prevResolve
	})

	incomplete := t.TempDir()
	if err := os.WriteFile(filepath.Join(incomplete, "server.mjs"), []byte("//"), 0o644); err != nil {
		t.Fatal(err)
	}
	resolveExistingForTest = func() (string, error) { return incomplete, nil }
	npmCalls := 0
	npmInstallForTest = func(_ context.Context, dir string) error {
		npmCalls++
		if dir != incomplete {
			t.Fatalf("npm dir = %q, want %q", dir, incomplete)
		}
		writePlaywrightModule(t, dir)
		return nil
	}

	d := NewDriver(incomplete, "node", "")
	got, err := d.ensureSidecarDir(context.Background())
	if err != nil {
		t.Fatalf("ensureSidecarDir: %v", err)
	}
	if got != incomplete {
		t.Fatalf("dir = %q, want %q", got, incomplete)
	}
	if !sidecarReady(got) {
		t.Fatal("repaired sidecar is not ready")
	}
	if npmCalls != 1 {
		t.Fatalf("npmCalls = %d, want 1", npmCalls)
	}
}
