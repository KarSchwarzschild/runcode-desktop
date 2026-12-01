package vaulttool

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"gitlab.ouc-online.com.cn/aibase/agentloop/tool"
)

type stubEnvUser struct {
	got string
	err error
}

func (s *stubEnvUser) UseVaultEnv(_ context.Context, _ string, nameOrURL string) (string, error) {
	s.got = nameOrURL
	if s.err != nil {
		return "", s.err
	}
	return "injected " + nameOrURL, nil
}

func TestUseVaultEnvRequiresNameOrURL(t *testing.T) {
	tl := NewEnv(&stubEnvUser{})
	res, err := tl.Run(context.Background(), json.RawMessage(`{}`), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.IsError {
		t.Fatalf("want error, got %+v", res)
	}
}

func TestUseVaultEnvDelegates(t *testing.T) {
	st := &stubEnvUser{}
	tl := NewEnv(st)
	raw, _ := json.Marshal(map[string]string{"name": "SITE_LOGIN"})
	res, err := tl.Run(context.Background(), raw, &tool.Context{SessionID: "s1"}, nil)
	if err != nil || res.IsError {
		t.Fatalf("err=%v res=%+v", err, res)
	}
	if st.got != "SITE_LOGIN" || !strings.Contains(res.Content[0].Text, "SITE_LOGIN") {
		t.Fatalf("got=%q res=%+v", st.got, res)
	}
}
