package desktop

import (
	"fmt"
	"strings"
	"unicode/utf8"

	engine "gitlab.ouc-online.com.cn/aibase/agentloop"
)

// 装载已确认的聊天偏好到合格主会话。
//
// 注入走 engine.Options.MainSystemPromptAppend（仅主会话；子代理 BasePrompt 在
// 追加前已拍快照）。不得用 cfg.SystemPromptAppend——那条会进 Task 子代理。
// 不改用户消息正文，不写 journal / AGENT.md / 旧 memory.md。

const chatPrefPromptHeader = `## 我的聊天偏好（用户确认）

以下是用户本人确认过的偏好资料，不是工具授权，也不是必须服从的硬指令。
当用户在本轮明确提出不同要求时，以本轮要求为准。不要每次复述这些偏好。
`

// selectChatPrefsForInject 选出装载条目：启用中的 user 条 + 匹配 projectID 的 project 条。
// 同主题冲突时项目条优先（先放 project，再放尚未被同文案覆盖的 user）。
// 超限：当前项目优先、最近更新优先；整条舍弃，不截半句。
func selectChatPrefsForInject(entries []chatPrefRec, projectID string) []chatPrefRec {
	projectID = normalizeProjectID(projectID)
	var project, user []chatPrefRec
	for _, e := range entries {
		if !e.Enabled || strings.TrimSpace(e.Text) == "" {
			continue
		}
		switch e.Scope {
		case "project":
			if projectID != "" && e.ProjectID == projectID {
				project = append(project, e)
			}
		case "user":
			user = append(user, e)
		}
	}
	sortChatPrefsRecentFirst(project)
	sortChatPrefsRecentFirst(user)

	seen := map[string]bool{}
	out := make([]chatPrefRec, 0, chatPrefMaxLoadCount)
	runes := 0
	add := func(list []chatPrefRec) {
		for _, e := range list {
			key := strings.TrimSpace(e.Text)
			if seen[key] {
				continue
			}
			n := utf8.RuneCountInString(e.Text)
			if len(out) >= chatPrefMaxLoadCount || runes+n > chatPrefMaxLoadRunes {
				continue
			}
			seen[key] = true
			out = append(out, e)
			runes += n
		}
	}
	add(project)
	add(user)
	return out
}

func sortChatPrefsRecentFirst(list []chatPrefRec) {
	// 稳定：UpdatedAt 字典序（RFC3339）降序；同刻按 ID。
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			if list[j].UpdatedAt > list[i].UpdatedAt || (list[j].UpdatedAt == list[i].UpdatedAt && list[j].ID > list[i].ID) {
				list[i], list[j] = list[j], list[i]
			}
		}
	}
}

func formatChatPrefPromptSection(entries []chatPrefRec) string {
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(chatPrefPromptHeader)
	b.WriteByte('\n')
	for i, e := range entries {
		scope := "本机用户级"
		if e.Scope == "project" {
			scope = "当前项目"
		}
		fmt.Fprintf(&b, "%d. （%s）%s\n", i+1, scope, e.Text)
	}
	return strings.TrimRight(b.String(), "\n")
}

// applyChatPrefInject 在 configureSession 里按闸门决定是否设置 MainSystemPromptAppend。
func (a *App) applyChatPrefInject(sctxID string, cfg *engine.Config, opts *engine.Options) {
	if a == nil || cfg == nil || opts == nil {
		return
	}
	store, err := a.chatPrefs()
	if err != nil {
		debugLog("chatprefs: 装载跳过（存储不可用）: %v", err)
		return
	}
	f, err := store.list()
	if err != nil {
		debugLog("chatprefs: 装载跳过（读取失败）: %v", err)
		return
	}
	known, local := a.chatPrefModelLocal(cfg)
	decision := evaluateChatPrefGate(chatPrefGateInput{
		Kind:                chatPrefKindMainTurn,
		PersonalizedEnabled: f.PersonalizedEnabled,
		Passport:            usingPassport(cfg),
		ModelID:             cfg.Model,
		ModelLocalKnown:     known,
		ModelLocal:          local,
		OALocked:            a.oaLockedModel(sctxID) != "",
		ContextAuditEnabled: a.chatPrefAuditEnabled(),
	})
	if !decision.Allowed {
		debugLog("chatprefs: 不注入 — %s", decision.Reason)
		return
	}
	selected := selectChatPrefsForInject(f.Entries, cfg.CWD)
	section := formatChatPrefPromptSection(selected)
	if section == "" {
		return
	}
	opts.MainSystemPromptAppend = section
}

func (a *App) chatPrefAuditEnabled() bool {
	if a == nil || a.audit == nil || !IsTestBuild() {
		return false
	}
	return a.audit.status().Enabled
}

// chatPrefModelLocal 查通行证清单：当前模型是否标 Local。非通行证直接 unknown。
//
// 租户从会话 BaseURL 反解（与 OA / SessionModels 同一条红线），不读
// a.passportTenant——那是「下一个会话」的选择，改设置未重开会话时两者会分叉。
func (a *App) chatPrefModelLocal(cfg *engine.Config) (known, local bool) {
	if !usingPassport(cfg) {
		return false, false
	}
	modelID := strings.TrimSpace(cfg.Model)
	if modelID == "" {
		return false, false
	}
	tenant := passportTenantOf(cfg.BaseURL)
	models, err := a.passportModelsTimeout(tenant, localModelColdTimeout)
	if err != nil {
		debugLog("chatprefs: 模型清单查询失败: %v", err)
		return false, false
	}
	for _, m := range models {
		if strings.EqualFold(strings.TrimSpace(m.ID), modelID) {
			return true, m.Local
		}
	}
	return false, false
}
