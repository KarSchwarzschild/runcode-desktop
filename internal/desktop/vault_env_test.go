package desktop

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/wt68/runcode/internal/protocol"
	"github.com/wt68/runcode/internal/vaulttool"
)

func TestLookupVaultViewRequiresExactEndpoint(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	app := New(&recordingSink{})
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name: "PORT_87650", URL: "http://127.0.0.1:87650/", Value: vaultTestSecret,
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := app.lookupVaultView("127.0.0.1:8765"); err == nil {
		t.Fatal("8765 must not match 87650")
	}
	if _, err := app.lookupVaultView("127.0.0.1"); err == nil {
		t.Fatal("host-only lookup must not substring-match a credential URL")
	}
}

func TestLookupVaultViewRejectsAmbiguousHostPort(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	app := New(&recordingSink{})
	for _, name := range []string{"LOGIN_A", "LOGIN_B"} {
		if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
			Name: name, URL: "http://example.test:8080/", Value: vaultTestSecret + name,
		}); err != nil {
			t.Fatal(err)
		}
	}

	_, err := app.lookupVaultView("example.test:8080")
	if err == nil || !strings.Contains(err.Error(), "多个") {
		t.Fatalf("want ambiguity error, got %v", err)
	}

	view, err := app.lookupVaultView("LOGIN_B")
	if err != nil {
		t.Fatal(err)
	}
	if view.Name != "LOGIN_B" {
		t.Fatalf("exact name resolved to %q", view.Name)
	}
}

func TestOfferVaultSaveAutoInjectUsesExactSavedEntry(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	const rotated = vaultTestSecret + "-rotated"
	app := New(&recordingSink{})
	if _, err := app.SetVaultAutoLogin(protocol.SetVaultAutoLoginRequest{AutoLogin: true}); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []protocol.SaveVaultEntryRequest{
		{Name: "ACCOUNT_A", URL: "http://same.test:8080/", Username: "alice", EnvKey: "VAULT_ACCOUNT_A", Value: vaultTestSecret},
		{Name: "ACCOUNT_B", URL: "http://same.test:8080/", Username: "alice", EnvKey: "VAULT_ACCOUNT_B", Value: vaultTestSecret + "-b"},
	} {
		if _, err := app.SaveVaultEntry(entry); err != nil {
			t.Fatal(err)
		}
	}

	live := map[string]string{}
	app.mu.Lock()
	app.sessions["s_offer_exact"] = &sessionEntry{
		id:              "s_offer_exact",
		toolEnvLive:     live,
		lastUserTextRaw: "new password " + rotated,
	}
	app.focused = "s_offer_exact"
	app.mu.Unlock()

	reqC := make(chan string, 1)
	app.vaultOffer = newVaultOfferBroker(func(name string, payload any) {
		if name == protocol.EventVaultOfferRequest {
			reqC <- payload.(protocol.VaultOfferRequest).ID
		}
	})
	type result struct {
		out string
		err error
	}
	done := make(chan result, 1)
	go func() {
		out, err := vaultOfferer{app: app}.OfferVaultSave(context.Background(), "s_offer_exact", vaulttool.Offer{
			Name: "ACCOUNT_B", URL: "http://same.test:8080/", Username: "alice", Secret: rotated,
		})
		done <- result{out: out, err: err}
	}()

	var reqID string
	select {
	case reqID = <-reqC:
	case got := <-done:
		t.Fatalf("offer returned before confirmation: out=%q err=%v", got.out, got.err)
	case <-time.After(2 * time.Second):
		t.Fatal("no offer request emitted")
	}
	if err := app.AnswerVaultOffer(protocol.AnswerVaultOfferRequest{
		ID: reqID, Name: "ACCOUNT_B", URL: "http://same.test:8080/", Username: "alice",
	}); err != nil {
		t.Fatal(err)
	}
	got := <-done
	if got.err != nil {
		t.Fatal(got.err)
	}
	if strings.Contains(got.out, rotated) {
		t.Fatalf("tool result leaked secret: %q", got.out)
	}
	if live["VAULT_ACCOUNT_B"] != rotated {
		t.Fatalf("expected ACCOUNT_B secret in VAULT_ACCOUNT_B, got %#v", live)
	}
	if _, leaked := live["VAULT_ACCOUNT_A"]; leaked {
		t.Fatalf("injected unrelated ACCOUNT_A: %#v", live)
	}
}
