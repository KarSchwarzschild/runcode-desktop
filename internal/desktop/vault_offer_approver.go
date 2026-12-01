package desktop

import (
	"context"

	"github.com/wt68/runcode/internal/vaulttool"
	"gitlab.ouc-online.com.cn/aibase/agentloop/permissions"
)

// vaultOfferApprover：offer_vault_save 永不记住、只允许一次（真正写入仍在工具 Run + 弹窗确认）。
type vaultOfferApprover struct {
	inner permissions.Approver
}

func (v vaultOfferApprover) Prompt(ctx context.Context, req permissions.ApprovalRequest) (permissions.ApprovalResponse, error) {
	switch req.Summary.ToolName {
	case vaulttool.Name, vaulttool.CollectName, vaulttool.UseClipboard, vaulttool.UseEnv:
		// ok
	default:
		return v.inner.Prompt(ctx, req)
	}
	req.Grantable = false
	resp, err := v.inner.Prompt(ctx, req)
	if err != nil || resp.Effect != permissions.EffectAllow {
		return resp, err
	}
	resp.Scope = permissions.ApprovalScopeOnce
	return resp, nil
}
