package desktop

import (
	"context"
	"errors"
	"strings"
	"time"

	"gitlab.ouc-online.com.cn/aibase/agentloop/host"
	"gitlab.ouc-online.com.cn/aibase/agentloop/sessions"
)

// chatPrefs 返回本应用的偏好库；失败时让调用方给出中文错误，不静默建空库覆盖损坏文件。
func (a *App) chatPrefs() (*chatPrefsStore, error) {
	return defaultChatPrefsStore()
}

// ListChatPrefs 返回「我的聊天偏好」全量列表与总开关（管理页用；装载筛选在切片 C）。
func (a *App) ListChatPrefs() (ChatPrefsView, error) {
	store, err := a.chatPrefs()
	if err != nil {
		return ChatPrefsView{}, wireError(err)
	}
	f, err := store.list()
	if err != nil {
		return ChatPrefsView{}, wireError(err)
	}
	return chatPrefsViewFromFile(f), nil
}

// SetChatPrefsPersonalized 开关「个性化使用」。关闭不删数据；新会话不再装载（切片 C）。
func (a *App) SetChatPrefsPersonalized(enabled bool) (ChatPrefsView, error) {
	store, err := a.chatPrefs()
	if err != nil {
		return ChatPrefsView{}, wireError(err)
	}
	f, err := store.setPersonalizedEnabled(enabled)
	if err != nil {
		return ChatPrefsView{}, wireError(err)
	}
	return chatPrefsViewFromFile(f), nil
}

// SaveChatPref 从来源 session+question 校验后写入一条偏好。
//
// Workspace 必须与来源会话 CWD 规范化后一致——弹窗打开时前端锁住的工作区；
// 用户切到另一项目再点确认时拒绝，避免把 A 的条写成 B。
func (a *App) SaveChatPref(req SaveChatPrefRequest) (ChatPrefEntry, error) {
	sessionID := strings.TrimSpace(req.SessionID)
	questionID := strings.TrimSpace(req.QuestionID)
	if sessionID == "" || questionID == "" {
		return ChatPrefEntry{}, wireError(errChatPrefNeedBinding)
	}
	ws, err := a.requireChatPrefQuestion(sessionID, questionID)
	if err != nil {
		return ChatPrefEntry{}, wireError(err)
	}
	locked := normalizeProjectID(req.Workspace)
	if locked == "" || locked != normalizeProjectID(ws) {
		return ChatPrefEntry{}, wireError(errChatPrefWorkspace)
	}
	store, err := a.chatPrefs()
	if err != nil {
		return ChatPrefEntry{}, wireError(err)
	}
	scope := string(req.Scope)
	projectID := ""
	if scope == "" || scope == "project" {
		scope = "project"
		projectID = locked
	}
	rec, err := store.appendEntry(req.Text, scope, projectID)
	if err != nil {
		return ChatPrefEntry{}, wireError(err)
	}
	return chatPrefEntryFromRec(rec), nil
}

// UpdateChatPref 按 ID+修订号更新文案或启用状态。
func (a *App) UpdateChatPref(req UpdateChatPrefRequest) (ChatPrefEntry, error) {
	store, err := a.chatPrefs()
	if err != nil {
		return ChatPrefEntry{}, wireError(err)
	}
	rec, err := store.updateEntry(req.ID, req.Revision, req.Text, req.Enabled)
	if err != nil {
		return ChatPrefEntry{}, wireError(err)
	}
	return chatPrefEntryFromRec(rec), nil
}

// DeleteChatPref 按 ID+修订号删除。
func (a *App) DeleteChatPref(req DeleteChatPrefRequest) error {
	store, err := a.chatPrefs()
	if err != nil {
		return wireError(err)
	}
	return wireError(store.deleteEntry(req.ID, req.Revision))
}

// requireChatPrefQuestion 确认来源提问仍可读，并返回该会话工作区。
// 不把提问原文写进偏好库——用户确认框里的短句才是要存的内容。
func (a *App) requireChatPrefQuestion(sessionID, questionID string) (workspace string, err error) {
	e, err := a.entryOf(sessionID)
	if err != nil {
		return "", errChatPrefBadQuestion
	}
	workspace = e.workspace
	if strings.TrimSpace(workspace) == "" {
		return "", errChatPrefBadQuestion
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err = a.mgr.WithIdleSession(ctx, sessionID, func(ctx context.Context, _ host.Session, backend sessions.Backend) error {
		_, err := sessions.ReadQuestion(ctx, backend, sessionID, questionID)
		return err
	})
	if err != nil {
		if errors.Is(err, errNoSession) {
			return "", errChatPrefBadQuestion
		}
		return "", errChatPrefBadQuestion
	}
	return workspace, nil
}

func chatPrefsViewFromFile(f chatPrefsFile) ChatPrefsView {
	out := ChatPrefsView{
		PersonalizedEnabled: f.PersonalizedEnabled,
		Entries:             make([]ChatPrefEntry, 0, len(f.Entries)),
	}
	for _, e := range f.Entries {
		out.Entries = append(out.Entries, chatPrefEntryFromRec(e))
	}
	return out
}

func chatPrefEntryFromRec(e chatPrefRec) ChatPrefEntry {
	return ChatPrefEntry{
		ID:        e.ID,
		Text:      e.Text,
		Scope:     ChatPrefScope(e.Scope),
		ProjectID: e.ProjectID,
		Enabled:   e.Enabled,
		Revision:  e.Revision,
		UpdatedAt: e.UpdatedAt,
	}
}
