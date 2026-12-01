package vaulttool

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"gitlab.ouc-online.com.cn/aibase/agentloop/tool"
)

type stubCollector struct {
	last CollectDraft
	err  error
	out  string
}

func (s *stubCollector) CollectVaultSecret(_ context.Context, _ string, d CollectDraft) (string, error) {
	s.last = d
	if s.err != nil {
		return "", s.err
	}
	if s.out != "" {
		return s.out, nil
	}
	return "ok", nil
}

func TestCollectRejectsSecretInToolArgs(t *testing.T) {
	tl := NewCollect(&stubCollector{})
	raw, _ := json.Marshal(map[string]string{
		"url": "http://127.0.0.1:8765/", "secret": "vault-test-marker-NOT-REAL",
	})
	res, err := tl.Run(context.Background(), raw, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !strings.Contains(res.Content[0].Text, "不得") {
		t.Fatalf("want reject secret arg, got %+v", res)
	}
}

func TestCollectDelegatesDraft(t *testing.T) {
	st := &stubCollector{out: "saved-meta"}
	tl := NewCollect(st)
	raw, _ := json.Marshal(map[string]string{
		"url": "http://127.0.0.1:8765/", "username": "testuser", "reason": "ssh",
	})
	res, err := tl.Run(context.Background(), raw, &tool.Context{SessionID: "s1"}, nil)
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if st.last.URL != "http://127.0.0.1:8765/" || st.last.Username != "testuser" {
		t.Fatalf("draft=%+v", st.last)
	}
}
