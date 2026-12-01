package desktop

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/wt68/runcode/internal/protocol"
)

func TestUseVaultClipboardMissingEntry(t *testing.T) {
	isolateConfigDir(t)
	app := New(&recordingSink{})
	app.vaultUse = newVaultUseBroker(func(string, any) {})
	_, err := vaultClipboardUser{app: app}.UseVaultClipboard(context.Background(), "", "NO_SUCH")
	if err == nil {
		t.Fatal("expected missing entry")
	}
}

func TestUseVaultClipboardConfirmCopiesWithoutLeaking(t *testing.T) {
	isolateConfigDir(t)
	if _, ok := protectSecret("probe"); !ok {
		t.Skip("本机无法 protectSecret")
	}
	app := New(&recordingSink{})
	if _, err := app.SaveVaultEntry(protocol.SaveVaultEntryRequest{Name: "PASSWORD", URL: "PASSWORD", Value: vaultTestSecret, Notes: "t"}); err != nil {
		t.Fatal(err)
	}
	var reqID string
	app.vaultUse = newVaultUseBroker(func(name string, payload any) {
		if name == protocol.EventVaultUseRequest {
			r := payload.(protocol.VaultUseRequest)
			reqID = r.ID
			if r.Name != "PASSWORD" || r.Action != "clipboard" {
				t.Errorf("bad request: %+v", r)
			}
		}
	})

	done := make(chan string, 1)
	written := make(chan string, 1)
	go func() {
		out, err := (vaultClipboardUser{
			app: app,
			writeClipboard: func(value string) error {
				written <- value
				return nil
			},
		}).UseVaultClipboard(context.Background(), "", "PASSWORD")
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
		t.Fatal("no use request")
	}
	if err := app.AnswerVaultUse(reqID); err != nil {
		t.Fatal(err)
	}
	out := <-done
	if strings.HasPrefix(out, "err:") {
		t.Fatal(out)
	}
	if strings.Contains(out, vaultTestSecret) {
		t.Fatalf("result leaked: %s", out)
	}
	if got := <-written; got != vaultTestSecret {
		t.Fatalf("clipboard received %q", got)
	}
}
