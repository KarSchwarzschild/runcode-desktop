package desktop

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/wt68/runcode/internal/protocol"
)

func TestOfferVaultSaveRejectsSecretNotInUserText(t *testing.T) {
	isolateConfigDir(t)
	app := New(&recordingSink{})
	app.vaultOffer = newVaultOfferBroker(func(string, any) {})
	_, err := vaultOfferer{app: app}.OfferVaultSave(context.Background(), "", "PASSWORD", "", vaultTestSecret)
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
	// 明文已在保险箱：后续发送会脱敏；再提议应直接成功，不弹窗。
	out, err := vaultOfferer{app: app}.OfferVaultSave(context.Background(), "", "OTHER", "", vaultTestSecret)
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
		}
	})
	app.mu.Lock()
	app.sessions["s_offer"] = &sessionEntry{id: "s_offer", lastUserText: "账号密码 " + vaultTestSecret}
	app.focused = "s_offer"
	app.mu.Unlock()

	done := make(chan string, 1)
	go func() {
		out, err := vaultOfferer{app: app}.OfferVaultSave(context.Background(), "s_offer", "PASSWORD", "note", vaultTestSecret)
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
	if err := app.AnswerVaultOffer(protocol.AnswerVaultOfferRequest{ID: reqID, Name: "PASSWORD", Label: "note"}); err != nil {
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
	if len(list.Entries) != 1 || list.Entries[0].Name != "PASSWORD" {
		t.Fatalf("list=%+v", list)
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
