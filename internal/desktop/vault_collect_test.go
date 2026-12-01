package desktop

import (
	"context"
	"testing"
	"time"

	"github.com/wt68/runcode/internal/protocol"
	"github.com/wt68/runcode/internal/vaulttool"
)

func TestCollectVaultSecretAutoInjectUsesExactSavedEntry(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	const collectedSecret = vaultTestSecret + "-collected"
	app := New(&recordingSink{})
	if _, err := app.SetVaultAutoLogin(protocol.SetVaultAutoLoginRequest{AutoLogin: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name: "COLLECT_A", URL: "http://collect.test:9090/", Username: "alice",
		EnvKey: "COLLECT_A", Value: vaultTestSecret,
	}); err != nil {
		t.Fatal(err)
	}

	live := map[string]string{}
	app.mu.Lock()
	app.sessions["s_collect_exact"] = &sessionEntry{id: "s_collect_exact", toolEnvLive: live}
	app.focused = "s_collect_exact"
	app.mu.Unlock()

	reqC := make(chan protocol.VaultCollectRequest, 1)
	app.vaultCollect = newVaultCollectBroker(func(name string, payload any) {
		if name == protocol.EventVaultCollectRequest {
			reqC <- payload.(protocol.VaultCollectRequest)
		}
	})
	type result struct {
		out string
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := vaultCollector{app: app}.CollectVaultSecret(context.Background(), "s_collect_exact", vaulttool.CollectDraft{
			URL: "http://collect.test:9090/", Username: "alice", EnvKey: "COLLECT_B",
		})
		done <- result{out: out, err: err}
	}()

	var req protocol.VaultCollectRequest
	select {
	case req = <-reqC:
	case got := <-done:
		t.Fatalf("collect returned before confirmation: out=%q err=%v", got.out, got.err)
	case <-time.After(2 * time.Second):
		t.Fatal("no collect request emitted")
	}
	if !req.AutoInject {
		t.Fatalf("request did not carry auto-inject: %+v", req)
	}
	if err := app.AnswerVaultCollect(protocol.AnswerVaultCollectRequest{
		ID: req.ID, URL: "http://collect.test:9090/", Username: "alice",
		EnvKey: "COLLECT_B", Password: collectedSecret,
	}); err != nil {
		t.Fatal(err)
	}
	got := <-done
	if got.err != nil {
		t.Fatal(got.err)
	}
	if live["COLLECT_B"] != collectedSecret {
		t.Fatalf("expected newly collected secret in COLLECT_B, got %#v", live)
	}
	if _, leaked := live["COLLECT_A"]; leaked {
		t.Fatalf("injected existing COLLECT_A: %#v", live)
	}
}
