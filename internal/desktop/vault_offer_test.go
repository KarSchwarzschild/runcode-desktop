package desktop

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/wt68/runcode/internal/protocol"
	"github.com/wt68/runcode/internal/vaulttool"
)

func TestOfferVaultSaveRejectsSecretNotInUserText(t *testing.T) {
	isolateConfigDir(t)
	app := New(&recordingSink{})
	app.vaultOffer = newVaultOfferBroker(func(string, any) {})
	_, err := vaultOfferer{app: app}.OfferVaultSave(context.Background(), "", vaulttool.Offer{
		Name: "PASSWORD", Secret: vaultTestSecret, URL: "http://x",
	})
	if err == nil || !strings.Contains(err.Error(), "未出现") {
		t.Fatalf("expected not-in-user error, got %v", err)
	}
}

func TestOfferVaultSaveAcceptsRawTextAfterRedaction(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	app := New(&recordingSink{})
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{
		Name: "EXISTING", URL: "EXISTING", Value: vaultTestSecret,
	}); err != nil {
		t.Fatal(err)
	}
	out, err := vaultOfferer{app: app}.OfferVaultSave(context.Background(), "", vaulttool.Offer{
		Name: "OTHER", URL: "http://x", Secret: vaultTestSecret,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "EXISTING") {
		t.Fatalf("expected already-saved message, got %q", out)
	}
}

func TestOfferVaultSaveUsesLastUserTextRaw(t *testing.T) {
	isolateConfigDir(t)
	app := New(&recordingSink{})
	app.vaultOffer = newVaultOfferBroker(func(string, any) {})
	app.mu.Lock()
	app.sessions["s_raw"] = &sessionEntry{
		id:              "s_raw",
		lastUserText:    "请用 【本机凭据：X】 登录",
		lastUserTextRaw: "请用 " + vaultTestSecret + " 登录",
	}
	app.focused = "s_raw"
	app.mu.Unlock()
	if !app.userTextContainsSecret("s_raw", vaultTestSecret) {
		t.Fatal("raw text should satisfy secret check after redaction")
	}
}

func TestOfferVaultSaveConfirmPersistsWithoutPlainResult(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	var reqID string
	app := New(&recordingSink{})
	app.vaultOffer = newVaultOfferBroker(func(name string, payload any) {
		if name == protocol.EventVaultOfferRequest {
			r := payload.(protocol.VaultOfferRequest)
			reqID = r.ID
			if r.URL == "" || r.Username != "testuser" {
				t.Errorf("offer request fields: %+v", r)
			}
		}
	})
	app.mu.Lock()
	app.sessions["s_offer"] = &sessionEntry{id: "s_offer", lastUserText: "账号密码 " + vaultTestSecret}
	app.focused = "s_offer"
	app.mu.Unlock()

	done := make(chan string, 1)
	go func() {
		out, err := vaultOfferer{app: app}.OfferVaultSave(context.Background(), "s_offer", vaulttool.Offer{
			URL: "http://127.0.0.1:8765/", Username: "testuser", Secret: vaultTestSecret, Notes: "登录",
		})
		if err != nil {
			done <- "err:" + err.Error()
			return
		}
		done <- out
	}()

	deadline := time.Now().Add(2 * time.Second)
	for reqID == "" && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if reqID == "" {
		t.Fatal("no offer request emitted")
	}
	if err := app.AnswerVaultOffer(protocol.AnswerVaultOfferRequest{
		ID: reqID, URL: "http://127.0.0.1:8765/", Username: "testuser", Notes: "登录",
	}); err != nil {
		t.Fatal(err)
	}
	out := <-done
	if strings.HasPrefix(out, "err:") {
		t.Fatal(out)
	}
	if strings.Contains(out, vaultTestSecret) {
		t.Fatalf("tool result leaked secret: %s", out)
	}
	list := app.ListVaultEntries()
	if len(list.Entries) != 1 || list.Entries[0].Username != "testuser" {
		t.Fatalf("list=%+v", list)
	}
	if list.Entries[0].URL != "http://127.0.0.1:8765/" {
		t.Fatalf("url=%q", list.Entries[0].URL)
	}
	raw, _ := json.Marshal(list)
	if strings.Contains(string(raw), vaultTestSecret) {
		t.Fatal("list leaked plaintext")
	}
}

func TestRedactVaultSecretsInText(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	app := New(&recordingSink{})
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{Name: "PASSWORD", Value: vaultTestSecret}); err != nil {
		t.Fatal(err)
	}
	got := app.redactVaultSecretsInText("请用 " + vaultTestSecret + " 登录")
	if strings.Contains(got, vaultTestSecret) {
		t.Fatalf("not redacted: %q", got)
	}
	if !strings.Contains(got, "【本机凭据：PASSWORD】") {
		t.Fatalf("missing marker: %q", got)
	}
}
