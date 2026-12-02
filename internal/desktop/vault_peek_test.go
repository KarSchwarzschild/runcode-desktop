package desktop

import (
	"strings"
	"testing"
)

func TestPeekVaultSecretAlwaysRefused(t *testing.T) {
	for _, key := range []string{"APPDATA", "XDG_CONFIG_HOME", "HOME", "USERPROFILE"} {
		t.Setenv(key, t.TempDir())
	}
	app := New(&recordingSink{})
	_, err := app.PeekVaultSecret(PeekVaultSecretRequest{ID: "any"})
	if err == nil || !strings.Contains(err.Error(), "不支持预览") {
		t.Fatalf("want preview refused, got %v", err)
	}
}
