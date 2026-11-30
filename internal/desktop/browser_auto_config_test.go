package desktop

import (
	"testing"
)

func TestBrowserAutoConfigDisabled(t *testing.T) {
	prev := testBuild
	testBuild = ""
	t.Cleanup(func() { testBuild = prev })

	t.Setenv(envBrowserAuto, "")
	t.Setenv(envBrowserOrigin, "http://127.0.0.1:8765")
	enabled, origin, ok := browserAutoConfig()
	if enabled || origin != "" || ok {
		t.Fatalf("disabled switch: enabled=%v origin=%q ok=%v", enabled, origin, ok)
	}
}

func TestBrowserAutoConfigMissingOrigin(t *testing.T) {
	prev := testBuild
	testBuild = ""
	t.Cleanup(func() { testBuild = prev })

	t.Setenv(envBrowserAuto, "1")
	t.Setenv(envBrowserOrigin, "")
	enabled, origin, ok := browserAutoConfig()
	if !enabled || origin != "" || ok {
		t.Fatalf("missing origin: enabled=%v origin=%q ok=%v; want enabled without ok", enabled, origin, ok)
	}
}

func TestBrowserAutoConfigTestBuildDefaults(t *testing.T) {
	prev := testBuild
	testBuild = "1"
	t.Cleanup(func() { testBuild = prev })

	t.Setenv(envBrowserAuto, "")
	t.Setenv(envBrowserOrigin, "")
	enabled, origin, ok := browserAutoConfig()
	if !enabled || !ok || origin != defaultBrowserOrigin {
		t.Fatalf("test build default: enabled=%v origin=%q ok=%v; want %q", enabled, origin, ok, defaultBrowserOrigin)
	}
}

func TestBrowserAutoConfigTestBuildForcedOff(t *testing.T) {
	prev := testBuild
	testBuild = "1"
	t.Cleanup(func() { testBuild = prev })

	t.Setenv(envBrowserAuto, "0")
	t.Setenv(envBrowserOrigin, "")
	enabled, origin, ok := browserAutoConfig()
	if enabled || origin != "" || ok {
		t.Fatalf("forced off: enabled=%v origin=%q ok=%v", enabled, origin, ok)
	}
}

func TestBrowserAutoConfigRejectsNonLoopback(t *testing.T) {
	t.Setenv(envBrowserAuto, "true")
	t.Setenv(envBrowserOrigin, "http://example.com")
	enabled, origin, ok := browserAutoConfig()
	if !enabled || origin != "" || ok {
		t.Fatalf("non-loopback: enabled=%v origin=%q ok=%v", enabled, origin, ok)
	}
}

func TestBrowserAutoConfigAcceptsLoopback(t *testing.T) {
	t.Setenv(envBrowserAuto, "1")
	t.Setenv(envBrowserOrigin, "http://127.0.0.1:8765/path?q=1#frag")
	enabled, origin, ok := browserAutoConfig()
	if !enabled || !ok {
		t.Fatalf("loopback: enabled=%v ok=%v", enabled, ok)
	}
	want := "http://127.0.0.1:8765"
	if origin != want {
		t.Fatalf("origin = %q, want %q", origin, want)
	}
}

func TestNormalizeBrowserOrigin(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"", "", false},
		{"not-a-url", "", false},
		{"file:///tmp/x", "", false},
		{"http://example.com:80", "", false},
		{"http://127.0.0.1:8765", "http://127.0.0.1:8765", true},
		{"https://localhost", "https://localhost", true},
		{"http://[::1]:8765/", "http://[::1]:8765", true},
		{"http://127.0.0.1:99999", "", false},
	}
	for _, tc := range cases {
		got, ok := normalizeBrowserOrigin(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Fatalf("normalizeBrowserOrigin(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestBrowserAutoEnabled(t *testing.T) {
	for _, raw := range []string{"1", "TRUE", "Yes", "on"} {
		if !browserAutoEnabled(raw) {
			t.Fatalf("browserAutoEnabled(%q) = false", raw)
		}
	}
	for _, raw := range []string{"", "0", "false", "no", "off", "2"} {
		if browserAutoEnabled(raw) {
			t.Fatalf("browserAutoEnabled(%q) = true", raw)
		}
	}
}
