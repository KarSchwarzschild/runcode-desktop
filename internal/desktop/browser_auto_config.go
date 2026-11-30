package desktop

import (
	"os"
	"strings"
)

// Browser automation is a desktop pilot. Release builds stay env-gated; test
// builds (--test / testBuild ldflag) default on with a loopback origin so a
// packaged EXE can run without exporting RUNCODE_BROWSER_*. Env still wins:
// RUNCODE_BROWSER_AUTO=0 forces off even on test builds; a set origin overrides
// the test default. Not a settings-page feature yet.
const (
	envBrowserAuto = "RUNCODE_BROWSER_AUTO"
)

// browserAutoConfig reads the desktop automation switch. Test builds default on;
// release builds require RUNCODE_BROWSER_AUTO. URL authority is validated by the
// browser tool and sidecar, so no desktop origin is part of registration.
func browserAutoConfig() (enabled bool, ok bool) {
	raw := os.Getenv(envBrowserAuto)
	if browserAutoForcedOff(raw) {
		return false, false
	}
	enabled = browserAutoEnabled(raw) || (raw == "" && IsTestBuild())
	return enabled, enabled
}

func browserAutoEnabled(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func browserAutoForcedOff(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "0", "false", "no", "off":
		return true
	default:
		return false
	}
}
