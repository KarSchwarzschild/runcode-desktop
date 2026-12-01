package desktop

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// 聊天偏好库：应用私有、用户确认后的短句集合。不写进项目仓库，也不进引擎旧 memory.md。
//
// 路径固定在 UserConfigDir/runcode/chat-prefs.json。串行 RMW + writeFileAtomic：
// 损坏时不覆盖原文件，返回中文错误，聊天可继续（只是偏好不可用）。

const (
	chatPrefsFileName     = "chat-prefs.json"
	chatPrefsSchemaVer    = 1
	chatPrefMaxTextRunes  = 200
	chatPrefMaxLoadCount  = 8   // 切片 C 装载上限；存储侧也用来约束明显失控写入
	chatPrefMaxLoadRunes  = 1000
	chatPrefMaxStoreCount = 200 // 本机总条数硬顶，防止无限堆积
)

var (
	errChatPrefEmptyText   = errors.New("偏好内容不能为空")
	errChatPrefTooLong     = fmt.Errorf("偏好不能超过 %d 个字", chatPrefMaxTextRunes)
	errChatPrefBadScope    = errors.New("偏好范围无效（仅支持 project 或 user）")
	errChatPrefSensitive   = errors.New("内容疑似包含口令、令牌或私钥，已拒绝保存")
	errChatPrefNotFound    = errors.New("找不到这条偏好（可能已删除）")
	errChatPrefConflict    = errors.New("这条偏好刚被改过，请刷新后再试")
	errChatPrefCorrupt     = errors.New("聊天偏好文件已损坏，请修复或删除后重试（未覆盖原文件）")
	errChatPrefStoreFull   = fmt.Errorf("聊天偏好已满（最多 %d 条），请先删除不用的条目", chatPrefMaxStoreCount)
	errChatPrefNeedBinding = errors.New("请从来源提问保存偏好（缺少会话或提问绑定）")
	errChatPrefBadQuestion = errors.New("来源提问不存在或不可用，无法保存偏好")
	errChatPrefWorkspace   = errors.New("工作区已切换，取消本次保存以免写错项目")
)

// chatPrefsFile 是落盘结构。PersonalizedEnabled 默认 false（产品：默认关闭）。
type chatPrefsFile struct {
	Version             int             `json:"version"`
	PersonalizedEnabled bool            `json:"personalizedEnabled"`
	Entries             []chatPrefRec   `json:"entries"`
}

type chatPrefRec struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	Scope     string `json:"scope"`
	ProjectID string `json:"projectId,omitempty"`
	Enabled   bool   `json:"enabled"`
	Revision  int    `json:"revision"`
	UpdatedAt string `json:"updatedAt"`
}

// chatPrefsStore 串行读写同一文件。path 可在测试里指到临时目录。
type chatPrefsStore struct {
	mu   sync.Mutex
	path string
}

func chatPrefsPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "runcode", chatPrefsFileName), nil
}

func newChatPrefsStore(path string) *chatPrefsStore {
	return &chatPrefsStore{path: path}
}

func defaultChatPrefsStore() (*chatPrefsStore, error) {
	path, err := chatPrefsPath()
	if err != nil {
		return nil, err
	}
	return newChatPrefsStore(path), nil
}

func (s *chatPrefsStore) load() (chatPrefsFile, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return chatPrefsFile{Version: chatPrefsSchemaVer, Entries: []chatPrefRec{}}, nil
		}
		return chatPrefsFile{}, err
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return chatPrefsFile{Version: chatPrefsSchemaVer, Entries: []chatPrefRec{}}, nil
	}
	var f chatPrefsFile
	if err := json.Unmarshal(data, &f); err != nil {
		return chatPrefsFile{}, errChatPrefCorrupt
	}
	if f.Version != 0 && f.Version != chatPrefsSchemaVer {
		return chatPrefsFile{}, errChatPrefCorrupt
	}
	if f.Version == 0 {
		f.Version = chatPrefsSchemaVer
	}
	if f.Entries == nil {
		f.Entries = []chatPrefRec{}
	}
	return f, nil
}

func (s *chatPrefsStore) save(f chatPrefsFile) error {
	f.Version = chatPrefsSchemaVer
	if f.Entries == nil {
		f.Entries = []chatPrefRec{}
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return writeFileAtomic(filepath.Dir(s.path), filepath.Base(s.path), data)
}

func (s *chatPrefsStore) withLock(fn func(*chatPrefsFile) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.load()
	if err != nil {
		return err
	}
	if err := fn(&f); err != nil {
		return err
	}
	return s.save(f)
}

func normalizeChatPrefText(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errChatPrefEmptyText
	}
	if utf8.RuneCountInString(text) > chatPrefMaxTextRunes {
		return "", errChatPrefTooLong
	}
	if chatPrefLooksSensitive(text) {
		return "", errChatPrefSensitive
	}
	return text, nil
}

func normalizeChatPrefScope(scope string) (string, error) {
	switch strings.TrimSpace(strings.ToLower(scope)) {
	case "project", "":
		return "project", nil
	case "user":
		return "user", nil
	default:
		return "", errChatPrefBadScope
	}
}

// normalizeProjectID 用绝对路径作为项目标识；失败则退回 Clean 后的原串。
// 不用显示名——改名不应让偏好「跟着显示名漂」到错误工作区。
func normalizeProjectID(workspace string) string {
	workspace = strings.TrimSpace(workspace)
	if workspace == "" {
		return ""
	}
	abs, err := filepath.Abs(workspace)
	if err != nil {
		return filepath.Clean(workspace)
	}
	return filepath.Clean(abs)
}

func newChatPrefID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "pref_" + hex.EncodeToString(b[:]), nil
}

func (s *chatPrefsStore) list() (chatPrefsFile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.load()
}

func (s *chatPrefsStore) setPersonalizedEnabled(enabled bool) (chatPrefsFile, error) {
	var out chatPrefsFile
	err := s.withLock(func(f *chatPrefsFile) error {
		f.PersonalizedEnabled = enabled
		out = *f
		return nil
	})
	return out, err
}

func (s *chatPrefsStore) appendEntry(text, scope, projectID string) (chatPrefRec, error) {
	text, err := normalizeChatPrefText(text)
	if err != nil {
		return chatPrefRec{}, err
	}
	scope, err = normalizeChatPrefScope(scope)
	if err != nil {
		return chatPrefRec{}, err
	}
	if scope == "project" {
		projectID = normalizeProjectID(projectID)
		if projectID == "" {
			return chatPrefRec{}, errors.New("项目级偏好需要有效的工作区")
		}
	} else {
		projectID = ""
	}
	id, err := newChatPrefID()
	if err != nil {
		return chatPrefRec{}, err
	}
	rec := chatPrefRec{
		ID:        id,
		Text:      text,
		Scope:     scope,
		ProjectID: projectID,
		Enabled:   true,
		Revision:  1,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	err = s.withLock(func(f *chatPrefsFile) error {
		if len(f.Entries) >= chatPrefMaxStoreCount {
			return errChatPrefStoreFull
		}
		// 同 scope+project+完全相同文案：幂等抬修订，不叠第二条。
		for i := range f.Entries {
			e := &f.Entries[i]
			if e.Scope == rec.Scope && e.ProjectID == rec.ProjectID && e.Text == rec.Text {
				e.Enabled = true
				e.Revision++
				e.UpdatedAt = rec.UpdatedAt
				rec = *e
				return nil
			}
		}
		f.Entries = append(f.Entries, rec)
		return nil
	})
	return rec, err
}

func (s *chatPrefsStore) updateEntry(id string, revision int, text string, enabled *bool) (chatPrefRec, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return chatPrefRec{}, errChatPrefNotFound
	}
	var textNorm string
	var err error
	if strings.TrimSpace(text) != "" {
		textNorm, err = normalizeChatPrefText(text)
		if err != nil {
			return chatPrefRec{}, err
		}
	}
	var out chatPrefRec
	err = s.withLock(func(f *chatPrefsFile) error {
		for i := range f.Entries {
			e := &f.Entries[i]
			if e.ID != id {
				continue
			}
			if e.Revision != revision {
				return errChatPrefConflict
			}
			if textNorm != "" {
				e.Text = textNorm
			}
			if enabled != nil {
				e.Enabled = *enabled
			}
			e.Revision++
			e.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			out = *e
			return nil
		}
		return errChatPrefNotFound
	})
	return out, err
}

func (s *chatPrefsStore) deleteEntry(id string, revision int) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errChatPrefNotFound
	}
	return s.withLock(func(f *chatPrefsFile) error {
		for i := range f.Entries {
			if f.Entries[i].ID != id {
				continue
			}
			if f.Entries[i].Revision != revision {
				return errChatPrefConflict
			}
			f.Entries = append(f.Entries[:i], f.Entries[i+1:]...)
			return nil
		}
		return errChatPrefNotFound
	})
}

// chatPrefLooksSensitive 是保守启发式：宁可误拒，也不在错误里回显原值。
func chatPrefLooksSensitive(text string) bool {
	lower := strings.ToLower(text)
	if strings.Contains(lower, "begin private key") || strings.Contains(lower, "begin rsa private") {
		return true
	}
	needles := []string{
		"password=", "password:", "passwd=", "passwd:",
		"secret=", "secret:", "api_key=", "api-key=", "apikey=",
		"access_token=", "access-token=", "bearer ",
		"sk-", "ghp_", "github_pat_", "xoxb-", "xoxp-", "akia",
	}
	for _, n := range needles {
		if strings.Contains(lower, n) {
			return true
		}
	}
	// 很长的无空格「像令牌」串：偏好应是短句说明，不应是一整段密钥。
	for _, part := range strings.Fields(text) {
		if len(part) >= 40 && looksLikeTokenBlob(part) {
			return true
		}
	}
	return false
}

func looksLikeTokenBlob(s string) bool {
	if utf8.RuneCountInString(s) < 40 {
		return false
	}
	alnum := 0
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '+' || r == '/' || r == '=' || r == '_' || r == '-' {
			alnum++
		}
	}
	return alnum*10 >= utf8.RuneCountInString(s)*9
}
