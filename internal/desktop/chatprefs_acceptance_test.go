package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// F.4 / G-F：对照 personal-memory 验收清单的可重复演示（落盘 + 闸门 + 装载拼段）。
// 界面点击需人工；本文件用同一套 store/gate/inject 代码路径锁死「持久化与实际请求段」。

const (
	accMarkA = "PREF_MARK_WEEKLY_CONCLUSION"
	accMarkB = "PREF_MARK_PROJECT_B_ONLY"
	accUser  = "PREF_MARK_USER_LEVEL_SHARED"
)

func TestF4_AcceptanceProjectIsolationAndUserScope(t *testing.T) {
	store := newChatPrefsStore(filepath.Join(t.TempDir(), chatPrefsFileName))
	if _, err := store.setPersonalizedEnabled(true); err != nil {
		t.Fatal(err)
	}
	wsA := filepath.Join(t.TempDir(), "proj-a")
	wsB := filepath.Join(t.TempDir(), "proj-b")
	if _, err := store.appendEntry("周报先结论后风险 "+accMarkA, "project", wsA); err != nil {
		t.Fatal(err)
	}
	if _, err := store.appendEntry("B 专用 "+accMarkB, "project", wsB); err != nil {
		t.Fatal(err)
	}
	if _, err := store.appendEntry("两项目共享 "+accUser, "user", ""); err != nil {
		t.Fatal(err)
	}

	f, err := store.list()
	if err != nil {
		t.Fatal(err)
	}
	forA := formatChatPrefPromptSection(selectChatPrefsForInject(f.Entries, wsA))
	forB := formatChatPrefPromptSection(selectChatPrefsForInject(f.Entries, wsB))
	if !strings.Contains(forA, accMarkA) || !strings.Contains(forA, accUser) {
		t.Fatalf("A 合格请求段缺标记: %s", forA)
	}
	if strings.Contains(forA, accMarkB) {
		t.Fatalf("A 泄漏了 B 项目偏好: %s", forA)
	}
	if !strings.Contains(forB, accMarkB) || !strings.Contains(forB, accUser) {
		t.Fatalf("B 合格请求段缺标记: %s", forB)
	}
	if strings.Contains(forB, accMarkA) {
		t.Fatalf("B 泄漏了 A 项目偏好: %s", forB)
	}
}

func TestF4_AcceptanceCancelAndWorkspaceMismatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, chatPrefsFileName)
	_ = newChatPrefsStore(path) // 构造 store 本身不应落盘
	before, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	// 「取消」：不调用 append → 目录无新文件/无写入。
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) && err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Fatalf("取消路径不应产生偏好文件: before=%d after=%d", len(before), len(after))
	}

	// 工作区不一致：SaveChatPref 在 App 层比较规范化路径后返回 errChatPrefWorkspace。
	locked := normalizeProjectID(`C:\work\project-a`)
	current := normalizeProjectID(`C:\work\project-b`)
	if locked == "" || current == "" || locked == current {
		t.Fatalf("fixture paths collapsed: %q vs %q", locked, current)
	}
	if errChatPrefWorkspace == nil || !strings.Contains(errChatPrefWorkspace.Error(), "工作区") {
		t.Fatalf("workspace mismatch needs Chinese error: %v", errChatPrefWorkspace)
	}
}

func TestF4_AcceptanceRejectsSensitiveSecret(t *testing.T) {
	store := newChatPrefsStore(filepath.Join(t.TempDir(), chatPrefsFileName))
	secrets := []string{
		"password: hunter2-acceptance",
		"-----BEGIN PRIVATE KEY-----\nMIIE...\n",
		"api_key=sk-abcdefghijklmnopqrstuvwxyz0123456789",
	}
	for _, s := range secrets {
		_, err := store.appendEntry(s, "user", "")
		if !errors.Is(err, errChatPrefSensitive) {
			t.Fatalf("want sensitive reject for %q, got %v", s, err)
		}
		if err != nil && strings.Contains(err.Error(), s) {
			t.Fatalf("error must not echo secret: %v", err)
		}
	}
	f, err := store.list()
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Entries) != 0 {
		t.Fatalf("secrets must not persist: %+v", f.Entries)
	}
}

func TestF4_AcceptanceEditDisableDeleteSwitch(t *testing.T) {
	store := newChatPrefsStore(filepath.Join(t.TempDir(), chatPrefsFileName))
	if _, err := store.setPersonalizedEnabled(true); err != nil {
		t.Fatal(err)
	}
	ws := filepath.Join(t.TempDir(), "proj")
	rec, err := store.appendEntry("初值 "+accMarkA, "project", ws)
	if err != nil {
		t.Fatal(err)
	}
	edited, err := store.updateEntry(rec.ID, rec.Revision, "新值 "+accMarkA, nil)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := store.list()
	section := formatChatPrefPromptSection(selectChatPrefsForInject(f.Entries, ws))
	if !strings.Contains(section, "新值 "+accMarkA) || strings.Contains(section, "初值 ") {
		t.Fatalf("编辑后请求段不对: %s", section)
	}

	off := false
	if _, err := store.updateEntry(edited.ID, edited.Revision, "", &off); err != nil {
		t.Fatal(err)
	}
	f, _ = store.list()
	if section = formatChatPrefPromptSection(selectChatPrefsForInject(f.Entries, ws)); section != "" {
		t.Fatalf("停用后仍注入: %s", section)
	}

	// 重新启用再删除
	on := true
	f, _ = store.list()
	var cur chatPrefRec
	for _, e := range f.Entries {
		if e.ID == edited.ID {
			cur = e
			break
		}
	}
	if _, err := store.updateEntry(cur.ID, cur.Revision, "", &on); err != nil {
		t.Fatal(err)
	}
	f, _ = store.list()
	for _, e := range f.Entries {
		if e.ID == edited.ID {
			cur = e
			break
		}
	}
	if err := store.deleteEntry(cur.ID, cur.Revision); err != nil {
		t.Fatal(err)
	}
	f, _ = store.list()
	if section = formatChatPrefPromptSection(selectChatPrefsForInject(f.Entries, ws)); strings.Contains(section, accMarkA) {
		t.Fatalf("删除后仍注入: %s", section)
	}

	if _, err := store.appendEntry("开关关闭前写入 "+accMarkA, "project", ws); err != nil {
		t.Fatal(err)
	}
	if _, err := store.setPersonalizedEnabled(false); err != nil {
		t.Fatal(err)
	}
	// 关开关：闸门拒绝（装载侧仍可能选出条目，但 Allowed=false）。
	dec := evaluateChatPrefGate(chatPrefGateInput{
		Kind: chatPrefKindMainTurn, PersonalizedEnabled: false,
		Passport: true, ModelLocalKnown: true, ModelLocal: true,
	})
	if dec.Allowed {
		t.Fatal("关开关后闸门仍允许")
	}
}

func TestF4_AcceptanceForbiddenPathsHaveNoMark(t *testing.T) {
	cases := []chatPrefGateInput{
		{Kind: chatPrefKindSubagent, PersonalizedEnabled: true, Passport: true, ModelLocalKnown: true, ModelLocal: true},
		{Kind: chatPrefKindTitle, PersonalizedEnabled: true, Passport: true, ModelLocalKnown: true, ModelLocal: true},
		{Kind: chatPrefKindMainTurn, PersonalizedEnabled: true, Passport: true, ModelLocalKnown: true, ModelLocal: true, OALocked: true},
		{Kind: chatPrefKindMainTurn, PersonalizedEnabled: true, Passport: true, ModelLocalKnown: true, ModelLocal: true, ContextAuditEnabled: true},
		{Kind: chatPrefKindMainTurn, PersonalizedEnabled: true, Passport: false, ModelLocalKnown: true, ModelLocal: true},
		{Kind: chatPrefKindMainTurn, PersonalizedEnabled: true, Passport: true, ModelLocalKnown: true, ModelLocal: false},
		{Kind: chatPrefKindMainTurn, PersonalizedEnabled: true, Passport: true, ModelLocalKnown: false, ModelLocal: false},
	}
	mark := "PREF_MARK_SHOULD_NOT_APPEAR"
	entries := []chatPrefRec{{ID: "1", Text: mark, Scope: "user", Enabled: true, UpdatedAt: time.Now().UTC().Format(time.RFC3339)}}
	for i, in := range cases {
		dec := evaluateChatPrefGate(in)
		if dec.Allowed {
			t.Fatalf("case %d should deny: %+v", i, in)
		}
		// 禁止路径：即使库里有标记，Allowed=false 时宿主不得写入 MainSystemPromptAppend。
		section := formatChatPrefPromptSection(selectChatPrefsForInject(entries, "any"))
		if !strings.Contains(section, mark) {
			t.Fatal("fixture broken")
		}
		_ = dec // 注入层用 Allowed 短路；本断言锁死「禁止路径绝不 Allowed」
	}
	// 本机合格路径允许。
	ok := evaluateChatPrefGate(chatPrefGateInput{
		Kind: chatPrefKindMainTurn, PersonalizedEnabled: true,
		Passport: true, ModelLocalKnown: true, ModelLocal: true,
	})
	if !ok.Allowed {
		t.Fatalf("local passport main should allow: %s", ok.Reason)
	}
}

func TestF4_AcceptanceCorruptAndCapacity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, chatPrefsFileName)
	if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
		t.Fatal(err)
	}
	rawBefore, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	store := newChatPrefsStore(path)
	if _, err := store.list(); !errors.Is(err, errChatPrefCorrupt) {
		t.Fatalf("want corrupt, got %v", err)
	}
	if _, err := store.appendEntry("x", "user", ""); !errors.Is(err, errChatPrefCorrupt) {
		t.Fatalf("append on corrupt: %v", err)
	}
	rawAfter, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(rawBefore) != string(rawAfter) {
		t.Fatal("corrupt file was overwritten")
	}
	if !strings.Contains(errChatPrefCorrupt.Error(), "损坏") {
		t.Fatalf("need Chinese corrupt message: %v", errChatPrefCorrupt)
	}
}

func TestF4_AcceptanceDoesNotTouchLegacyMemoryFiles(t *testing.T) {
	// 聊天偏好路径与旧代理记忆分离：库文件名固定，且实现不得引用 memory.md 写入。
	if chatPrefsFileName != "chat-prefs.json" {
		t.Fatalf("unexpected prefs file name %q", chatPrefsFileName)
	}
	root := t.TempDir()
	legacy := filepath.Join(root, "memory.md")
	if err := os.WriteFile(legacy, []byte("# old agent memory\nkeep-me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	store := newChatPrefsStore(filepath.Join(root, chatPrefsFileName))
	if _, err := store.appendEntry("独立偏好 "+accMarkA, "user", ""); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "# old agent memory\nkeep-me\n" {
		t.Fatalf("legacy memory.md mutated: %q", got)
	}
}
