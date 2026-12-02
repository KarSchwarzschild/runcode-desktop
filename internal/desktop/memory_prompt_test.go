package desktop

import (
	"strings"
	"testing"

	engine "gitlab.ouc-online.com.cn/aibase/agentloop"
	"gitlab.ouc-online.com.cn/aibase/agentloop/host"
)

func TestMemoryGuidancePromptCoversAskThenSaveAndScopes(t *testing.T) {
	t.Parallel()
	for _, want := range []string{
		"Remember",
		"立刻调用",
		"先问再写",
		"用户记忆",
		"项目记忆",
		`scope "user"`,
		`scope "project"`,
		"不要 silently",
	} {
		if !strings.Contains(memoryGuidancePrompt, want) {
			t.Fatalf("memoryGuidancePrompt missing %q", want)
		}
	}
}

func TestAppendMainSystemPromptMerges(t *testing.T) {
	t.Parallel()
	var opts engine.Options
	appendMainSystemPrompt(&opts, "FIRST")
	appendMainSystemPrompt(&opts, "SECOND")
	if got := opts.MainSystemPromptAppend; got != "FIRST\n\nSECOND" {
		t.Fatalf("got %q", got)
	}
	appendMainSystemPrompt(nil, "x")
	appendMainSystemPrompt(&opts, "  ")
	if opts.MainSystemPromptAppend != "FIRST\n\nSECOND" {
		t.Fatalf("blank append mutated: %q", opts.MainSystemPromptAppend)
	}
}

func TestConfigureSessionInstallsMemoryGuidance(t *testing.T) {
	app := New(&recordingSink{})
	ws := t.TempDir()
	sctx := host.SessionContext{
		ID:       "sess_mem_prompt",
		Approver: host.NewAsyncApprover(func(string, any) {}, ws),
		Emit:     func(string, any) {},
	}
	cfg := engine.Config{CWD: ws, PermissionMode: "interactive"}
	var opts engine.Options
	app.configureSession(sctx, &cfg, &opts)
	if !strings.Contains(opts.MainSystemPromptAppend, memoryGuidancePrompt) {
		t.Fatalf("MainSystemPromptAppend missing memory guidance:\n%s", opts.MainSystemPromptAppend)
	}
	// 须走主会话专用口子，不能进会下发到子代理的 SystemPromptAppend。
	if strings.Contains(cfg.SystemPromptAppend, "何时写入、写到哪一层") {
		t.Fatalf("memory guidance leaked into Config.SystemPromptAppend: %q", cfg.SystemPromptAppend)
	}
}
