package desktop

import "testing"

func TestBrowserAutoConfigDisabled(t *testing.T) {
	prev := testBuild
	testBuild = ""
	t.Cleanup(func() { testBuild = prev })

	t.Setenv(envBrowserAuto, "")
	t.Setenv("RUNCODE_BROWSER_ORIGIN", "http://127.0.0.1:8765")
	enabled, ok := browserAutoConfig()
	if enabled || ok {
		t.Fatalf("disabled switch: enabled=%v ok=%v", enabled, ok)
	}
}

func TestBrowserAutoConfigReleaseExplicitEnabledWithoutOrigin(t *testing.T) {
	prev := testBuild
	testBuild = ""
	t.Cleanup(func() { testBuild = prev })

	t.Setenv(envBrowserAuto, "1")
	t.Setenv("RUNCODE_BROWSER_ORIGIN", "")
	enabled, ok := browserAutoConfig()
	if !enabled || !ok {
		t.Fatalf("explicit enable: enabled=%v ok=%v", enabled, ok)
	}
}

func TestBrowserAutoConfigTestBuildDefaults(t *testing.T) {
	prev := testBuild
	testBuild = "1"
	t.Cleanup(func() { testBuild = prev })

	t.Setenv(envBrowserAuto, "")
	t.Setenv("RUNCODE_BROWSER_ORIGIN", "")
	enabled, ok := browserAutoConfig()
	if !enabled || !ok {
		t.Fatalf("test build default: enabled=%v ok=%v", enabled, ok)
	}
}

func TestBrowserAutoConfigTestBuildForcedOff(t *testing.T) {
	prev := testBuild
	testBuild = "1"
	t.Cleanup(func() { testBuild = prev })

	t.Setenv(envBrowserAuto, "0")
	t.Setenv("RUNCODE_BROWSER_ORIGIN", "")
	enabled, ok := browserAutoConfig()
	if enabled || ok {
		t.Fatalf("forced off: enabled=%v ok=%v", enabled, ok)
	}
}

func TestBrowserAutoConfigIgnoresLegacyOrigin(t *testing.T) {
	prev := testBuild
	testBuild = ""
	t.Cleanup(func() { testBuild = prev })

	t.Setenv(envBrowserAuto, "1")
	for _, origin := range []string{"", "http://example.com", "not-a-url"} {
		t.Setenv("RUNCODE_BROWSER_ORIGIN", origin)
		enabled, ok := browserAutoConfig()
		if !enabled || !ok {
			t.Fatalf("legacy origin %q changed result: enabled=%v ok=%v", origin, enabled, ok)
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
