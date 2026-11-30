package desktop

import (
	"strings"
	"testing"

	"github.com/wt68/runcode/internal/browserautotool"
	engine "gitlab.ouc-online.com.cn/aibase/agentloop"
	"gitlab.ouc-online.com.cn/aibase/agentloop/host"
)

func TestConfigureSessionRegistersBrowserAutoWhenEnabled(t *testing.T) {
	t.Setenv(envBrowserAuto, "1")
	t.Setenv(envBrowserOrigin, "http://127.0.0.1:8765")

	app := New(&recordingSink{})
	ws := t.TempDir()
	sctx := host.SessionContext{
		ID:         "sess_browser_auto",
		Generation: "gen1",
		Approver:   host.NewAsyncApprover(func(string, any) {}, ws),
		Emit:       func(string, any) {},
	}
	cfg := engine.Config{CWD: ws, PermissionMode: "interactive"}
	var opts engine.Options
	app.configureSession(sctx, &cfg, &opts)

	toolNames := make([]string, len(opts.ExtraTools))
	for i, tl := range opts.ExtraTools {
		toolNames[i] = tl.Name()
	}
	joined := strings.Join(toolNames, ",")
	base := "open_preview,ReadOffice,plan_write,install_runtime,open_browser"
	wantSuffix := "," + strings.Join([]string{
		browserautotool.NameNavigate,
		browserautotool.NameSnapshot,
		browserautotool.NameClick,
		browserautotool.NameType,
	}, ",")
	if !strings.HasPrefix(joined, base) || !strings.HasSuffix(joined, wantSuffix) {
		t.Fatalf("ExtraTools = %v, want %s%s…", toolNames, base, wantSuffix)
	}
	if !strings.Contains(cfg.SystemPromptAppend, "Browser automation") {
		t.Fatalf("system prompt missing browser automation section: %q", cfg.SystemPromptAppend)
	}
}

func TestBrowserAutoRegistryIsolatesSessions(t *testing.T) {
	reg := newBrowserAutoRegistry()
	a := reg.Bind("s1", "g1", "http://127.0.0.1:8765")
	b := reg.Bind("s2", "g1", "http://127.0.0.1:8765")
	if a == b {
		t.Fatal("different sessions must not share the same Session value")
	}
	a2 := reg.Bind("s1", "g1", "http://127.0.0.1:8765")
	if a != a2 {
		t.Fatal("same id+generation must reuse Session")
	}
	reg.Close("s1", "g1")
	a3 := reg.Bind("s1", "g1", "http://127.0.0.1:8765")
	if a3 == a {
		t.Fatal("after Close, Bind must create a new Session")
	}
}

func TestHostToolClassesIncludeBrowserAuto(t *testing.T) {
	for _, name := range []string{
		browserautotool.NameNavigate,
		browserautotool.NameSnapshot,
		browserautotool.NameClick,
		browserautotool.NameType,
	} {
		if _, ok := hostToolClasses[name]; !ok {
			t.Fatalf("missing class for %s", name)
		}
	}
}
