package desktop

import (
	"strings"
	"testing"
)

func TestChatPrefGateAllowsLocalPassportMainTurn(t *testing.T) {
	t.Parallel()
	got := evaluateChatPrefGate(chatPrefGateInput{
		Kind:                chatPrefKindMainTurn,
		PersonalizedEnabled: true,
		Passport:            true,
		ModelID:             "qwen-local",
		ModelLocalKnown:     true,
		ModelLocal:          true,
	})
	if !got.Allowed {
		t.Fatalf("expected allow, got deny: %s", got.Reason)
	}
}

func TestChatPrefGateDeniesForbiddenPaths(t *testing.T) {
	t.Parallel()
	base := chatPrefGateInput{
		Kind:                chatPrefKindMainTurn,
		PersonalizedEnabled: true,
		Passport:            true,
		ModelID:             "qwen-local",
		ModelLocalKnown:     true,
		ModelLocal:          true,
	}
	cases := []struct {
		name string
		mut  func(*chatPrefGateInput)
		want string
	}{
		{
			name: "personalized off",
			mut:  func(in *chatPrefGateInput) { in.PersonalizedEnabled = false },
			want: "个性化已关闭",
		},
		{
			name: "subagent",
			mut:  func(in *chatPrefGateInput) { in.Kind = chatPrefKindSubagent },
			want: "子代理请求不装载聊天偏好",
		},
		{
			name: "title",
			mut:  func(in *chatPrefGateInput) { in.Kind = chatPrefKindTitle },
			want: "标题生成不装载聊天偏好",
		},
		{
			name: "aux",
			mut:  func(in *chatPrefGateInput) { in.Kind = chatPrefKindAux },
			want: "辅助调用不装载聊天偏好",
		},
		{
			name: "unknown kind",
			mut:  func(in *chatPrefGateInput) { in.Kind = chatPrefRequestKind("weird") },
			want: "未知请求类型，拒绝装载聊天偏好",
		},
		{
			name: "oa locked",
			mut:  func(in *chatPrefGateInput) { in.OALocked = true },
			want: "OA 锁定会话不装载聊天偏好",
		},
		{
			name: "context audit",
			mut:  func(in *chatPrefGateInput) { in.ContextAuditEnabled = true },
			want: "上下文审核开启时不装载聊天偏好",
		},
		{
			name: "custom endpoint",
			mut: func(in *chatPrefGateInput) {
				in.Passport = false
				in.ModelID = "ollama-on-localhost"
			},
			want: "非通行证连接不能使用聊天偏好",
		},
		{
			name: "catalog miss",
			mut: func(in *chatPrefGateInput) {
				in.ModelLocalKnown = false
				in.ModelLocal = false
			},
			want: "无法确认模型是否为本机推理",
		},
		{
			name: "passport cloud model",
			mut: func(in *chatPrefGateInput) {
				in.ModelID = "cloud-gpt"
				in.ModelLocal = false
			},
			want: "当前通行证模型未标记为本地推理",
		},
		{
			name: "loopback does not override missing local flag",
			mut: func(in *chatPrefGateInput) {
				// 故意不提供 URL 字段：闸门根本不看地址，哪怕调用方以为是本机。
				in.Passport = false
				in.ModelLocalKnown = true
				in.ModelLocal = true
			},
			want: "非通行证连接不能使用聊天偏好",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			in := base
			tc.mut(&in)
			got := evaluateChatPrefGate(in)
			if got.Allowed {
				t.Fatalf("expected deny (%s), got allow", tc.want)
			}
			if !strings.Contains(got.Reason, tc.want) {
				t.Fatalf("reason = %q, want containing %q", got.Reason, tc.want)
			}
		})
	}
}
