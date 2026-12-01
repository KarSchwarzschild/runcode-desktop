package desktop

import (
	"context"
	"testing"

	"github.com/wt68/runcode/internal/vaulttool"
	"gitlab.ouc-online.com.cn/aibase/agentloop/permissions"
)

type countingApprover struct {
	calls int
	resp  permissions.ApprovalResponse
}

func (a *countingApprover) Prompt(_ context.Context, _ permissions.ApprovalRequest) (permissions.ApprovalResponse, error) {
	a.calls++
	return a.resp, nil
}

func TestVaultToolApproverAllowsOnceWithoutInnerPrompt(t *testing.T) {
	for _, tool := range []string{
		vaulttool.Name,
		vaulttool.CollectName,
		vaulttool.UseClipboard,
		vaulttool.UseEnv,
	} {
		inner := &countingApprover{resp: permissions.ApprovalResponse{Effect: permissions.EffectDeny}}
		got, err := (vaultToolApprover{inner: inner}).Prompt(context.Background(), permissions.ApprovalRequest{
			Summary: permissions.ApprovalSummary{ToolName: tool},
		})
		if err != nil {
			t.Fatal(err)
		}
		if inner.calls != 0 {
			t.Fatalf("%s called generic approver %d times", tool, inner.calls)
		}
		if got.Effect != permissions.EffectAllow || got.Scope != permissions.ApprovalScopeOnce {
			t.Fatalf("%s response=%+v", tool, got)
		}
	}
}

func TestVaultToolApproverDelegatesOtherTools(t *testing.T) {
	inner := &countingApprover{resp: permissions.ApprovalResponse{Effect: permissions.EffectDeny}}
	got, err := (vaultToolApprover{inner: inner}).Prompt(context.Background(), permissions.ApprovalRequest{
		Summary: permissions.ApprovalSummary{ToolName: "Bash"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if inner.calls != 1 || got.Effect != permissions.EffectDeny {
		t.Fatalf("calls=%d response=%+v", inner.calls, got)
	}
}
