package desktop

import (
	"net"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// Browser automation is a desktop pilot. Release builds stay env-gated; test
// builds (--test / testBuild ldflag) default on with a loopback origin so a
// packaged EXE can run without exporting RUNCODE_BROWSER_*. Env still wins:
// RUNCODE_BROWSER_AUTO=0 forces off even on test builds; a set origin overrides
// the test default. Not a settings-page feature yet.
const (
	envBrowserAuto   = "RUNCODE_BROWSER_AUTO"
	envBrowserOrigin = "RUNCODE_BROWSER_ORIGIN"

	// defaultBrowserOrigin is the pilot page for test builds when origin env is unset.
	defaultBrowserOrigin = "http://127.0.0.1:8765"
)

// browserAutoConfig reads the pilot switch and bound origin.
//
// ok is true only when automation is enabled and the origin is a usable
// http(s) loopback URL. Callers treat !ok as "do not register tools" —
// including the case where the switch is on but the origin is missing or bad,
// so a misconfigured process never exposes half-wired tools.
//
// Other localhost ports are other services: the bound origin's host:port is the
// only allowed pilot source (enforced again at navigate time).
func browserAutoConfig() (enabled bool, origin string, ok bool) {
	raw := os.Getenv(envBrowserAuto)
	if browserAutoForcedOff(raw) {
		return false, "", false
	}
	enabled = browserAutoEnabled(raw) || (raw == "" && IsTestBuild())
	if !enabled {
		return false, "", false
	}
	originRaw := strings.TrimSpace(os.Getenv(envBrowserOrigin))
	if originRaw == "" && IsTestBuild() {
		originRaw = defaultBrowserOrigin
	}
	origin, ok = normalizeBrowserOrigin(originRaw)
	if !ok {
		return true, "", false
	}
	return true, origin, true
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

// normalizeBrowserOrigin accepts http(s) URLs whose host is loopback and returns
// a stable origin string (scheme://host[:port], no path/query/fragment).
func normalizeBrowserOrigin(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Opaque != "" || u.User != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || !browserOriginLoopback(host) {
		return "", false
	}
	port := u.Port()
	if port != "" {
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return "", false
		}
		port = strconv.Itoa(n)
	}
	var authority string
	if port != "" {
		authority = net.JoinHostPort(host, port)
	} else if strings.Contains(host, ":") {
		authority = "[" + host + "]"
	} else {
		authority = host
	}
	return scheme + "://" + authority, true
}

func browserOriginLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Zone() == "" && ip.IsLoopback()
}
