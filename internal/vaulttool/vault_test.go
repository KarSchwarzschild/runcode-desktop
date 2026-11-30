package vaulttool

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"gitlab.ouc-online.com.cn/aibase/agentloop/tool"
)

type stubOfferer struct {
	lastSecret string
	err        error
	out        string
}

func (s *stubOfferer) OfferVaultSave(_ context.Context, _, _, _, secret string) (string, error) {
	s.lastSecret = secret
	if s.err != nil {
		return "", s.err
	}
	if s.out != "" {
		return s.out, nil
	}
	return "saved", nil
}

func TestOfferVaultSaveParsesAndDelegates(t *testing.T) {
	st := &stubOfferer{out: "ok-meta"}
	tl := New(st)
	raw, _ := json.Marshal(map[string]string{
		"name":   "PASSWORD",
		"label":  "x",
		"secret": "vault-test-marker-NOT-REAL",
	})
	res, err := tl.Run(context.Background(), raw, &tool.Context{SessionID: "s1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Content) != 1 || res.Content[0].Text != "ok-meta" {
		t.Fatalf("content=%+v", res.Content)
	}
	if st.lastSecret != "vault-test-marker-NOT-REAL" {
		t.Fatalf("secret=%q", st.lastSecret)
	}
	if strings.Contains(res.Content[0].Text, "vault-test-marker-NOT-REAL") {
		t.Fatal("result must not echo plaintext")
	}
}

func TestOfferVaultSaveRequiresFields(t *testing.T) {
	tl := New(&stubOfferer{})
	if _, err := tl.Run(context.Background(), json.RawMessage(`{"name":"A"}`), nil, nil); err == nil {
		t.Fatal("expected error for missing secret")
	}
}

func TestOfferVaultSaveSurfacesOfferErrorInResult(t *testing.T) {
	st := &stubOfferer{err: errSentinel("用户取消了保存到保险箱")}
	tl := New(st)
	raw, _ := json.Marshal(map[string]string{
		"name": "PASSWORD", "secret": "vault-test-marker-NOT-REAL",
	})
	res, err := tl.Run(context.Background(), raw, &tool.Context{SessionID: "s1"}, nil)
	if err != nil {
		t.Fatalf("Run should not return err (UI needs content): %v", err)
	}
	if !res.IsError || len(res.Content) == 0 || !strings.Contains(res.Content[0].Text, "取消") {
		t.Fatalf("want IsError with message, got %+v", res)
	}
}

type errSentinel string

func (e errSentinel) Error() string { return string(e) }
