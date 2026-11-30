package vaulttool

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"gitlab.ouc-online.com.cn/aibase/agentloop/tool"
)

type stubOfferer struct {
	last Offer
	err  error
	out  string
}

func (s *stubOfferer) OfferVaultSave(_ context.Context, _ string, offer Offer) (string, error) {
	s.last = offer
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
		"url":      "http://127.0.0.1:8765/",
		"username": "testuser",
		"secret":   "vault-test-marker-NOT-REAL",
		"notes":    "login",
	})
	res, err := tl.Run(context.Background(), raw, &tool.Context{SessionID: "s1"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.IsError || len(res.Content) != 1 || res.Content[0].Text != "ok-meta" {
		t.Fatalf("content=%+v", res)
	}
	if st.last.Secret != "vault-test-marker-NOT-REAL" || st.last.Username != "testuser" {
		t.Fatalf("offer=%+v", st.last)
	}
}

func TestOfferVaultSaveRejectsUsernameAsSecret(t *testing.T) {
	tl := New(&stubOfferer{})
	cases := []map[string]string{
		{"url": "http://127.0.0.1:8765/", "username": "testuser", "secret": "testuser"},
		{"name": "TESTUSER", "label": "127.0.0.1:8765 登录用户名", "secret": "testuser"},
	}
	for _, c := range cases {
		raw, _ := json.Marshal(c)
		res, err := tl.Run(context.Background(), raw, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError || !strings.Contains(res.Content[0].Text, "密码") {
			t.Fatalf("want username-as-secret rejection for %v, got %+v", c, res)
		}
	}
}

func TestOfferVaultSaveRejectsUsernameOnlySplit(t *testing.T) {
	tl := New(&stubOfferer{})
	raw, _ := json.Marshal(map[string]string{
		"name": "LOGIN_USER", "label": "127.0.0.1:8765 登录用户名", "secret": "alice",
	})
	res, err := tl.Run(context.Background(), raw, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !strings.Contains(res.Content[0].Text, "不要单独保存用户名") {
		t.Fatalf("want split rejection, got %+v", res)
	}
}

func TestOfferVaultSaveAllowsCombinedLogin(t *testing.T) {
	st := &stubOfferer{out: "ok"}
	tl := New(st)
	raw, _ := json.Marshal(map[string]string{
		"url": "http://127.0.0.1:8765/", "username": "testuser",
		"secret": "vault-test-marker-NOT-REAL", "notes": "登录",
	})
	res, err := tl.Run(context.Background(), raw, nil, nil)
	if err != nil || res.IsError {
		t.Fatalf("combined login should pass: err=%v res=%+v", err, res)
	}
	if st.last.URL != "http://127.0.0.1:8765/" || st.last.Username != "testuser" {
		t.Fatalf("offer=%+v", st.last)
	}
}

func TestOfferVaultSaveRequiresSecret(t *testing.T) {
	tl := New(&stubOfferer{})
	res, err := tl.Run(context.Background(), json.RawMessage(`{"url":"http://x"}`), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError || !strings.Contains(res.Content[0].Text, "必填") {
		t.Fatalf("want missing-secret soft error, got %+v", res)
	}
}

func TestOfferVaultSaveSurfacesOfferErrorInResult(t *testing.T) {
	st := &stubOfferer{err: errSentinel("用户取消了保存到保险箱")}
	tl := New(st)
	raw, _ := json.Marshal(map[string]string{
		"url": "http://127.0.0.1:8765/", "secret": "vault-test-marker-NOT-REAL",
	})
	res, err := tl.Run(context.Background(), raw, &tool.Context{SessionID: "s1"}, nil)
	if err != nil {
		t.Fatalf("Run should not return err: %v", err)
	}
	if !res.IsError || len(res.Content) == 0 || !strings.Contains(res.Content[0].Text, "取消") {
		t.Fatalf("want IsError with message, got %+v", res)
	}
}

type errSentinel string

func (e errSentinel) Error() string { return string(e) }
