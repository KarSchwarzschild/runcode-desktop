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
		"个性化与长期记忆",
		"Remember",
		"立刻 Remember",
		"先复述并询问",
		"禁止先写后问",
		"user：",
		"project（默认）",
		"不要写入",
	} {
		if !strings.Contains(memoryGuidancePrompt, want) {
			t.Fatalf("memoryGuidancePrompt missing %q\n%s", want, memoryGuidancePrompt)
		}
	}
	// 保持集中：避免再展开成长清单式口令表挤占主提示。
	if strings.Count(memoryGuidancePrompt, "\n") > 24 {
		t.Fatalf("memory guidance too long (%d lines)", strings.Count(memoryGuidancePrompt, "\n"))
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
	if strings.Contains(cfg.SystemPromptAppend, "个性化与长期记忆") {
		t.Fatalf("memory guidance leaked into Config.SystemPromptAppend: %q", cfg.SystemPromptAppend)
	}
}

func TestConfigureSessionInstallsPersonalizationMainPrompt(t *testing.T) {
	isolateConfigDir(t)
	app := New(&recordingSink{})
	if _, err := app.SavePersonalizationSettings(PersonalizationSettings{
		Style:         PersonalizationStyleEfficient,
		Emoji:         PersonalizationLevelReduced,
		HeadingsLists: PersonalizationLevelEnhanced,
	}); err != nil {
		t.Fatalf("SavePersonalizationSettings() error = %v", err)
	}

	ws := t.TempDir()
	sctx := host.SessionContext{
		ID:       "sess_personalization_prompt",
		Approver: host.NewAsyncApprover(func(string, any) {}, ws),
		Emit:     func(string, any) {},
	}
	cfg := engine.Config{CWD: ws, PermissionMode: "interactive"}
	var opts engine.Options
	app.configureSession(sctx, &cfg, &opts)

	for _, want := range []string{"高效务实", "不使用 emoji", "标题和小节"} {
		if !strings.Contains(opts.MainSystemPromptAppend, want) {
			t.Fatalf("MainSystemPromptAppend missing %q:\n%s", want, opts.MainSystemPromptAppend)
		}
		if strings.Contains(cfg.SystemPromptAppend, want) {
			t.Fatalf("personalization prompt leaked into Config.SystemPromptAppend: %q", cfg.SystemPromptAppend)
		}
	}
}
