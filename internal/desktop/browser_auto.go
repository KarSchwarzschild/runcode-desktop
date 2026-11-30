package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sync"

	"github.com/wt68/runcode/internal/browserautotool"
	engine "gitlab.ouc-online.com.cn/aibase/agentloop"
	"gitlab.ouc-online.com.cn/aibase/agentloop/permissions"
)

// browserAutoPrompt is appended only when browser_* tools are actually registered.
// Preview exceptions must not be confused with these tools: open_browser still
// hands pages to the system browser; automation uses an isolated profile only.
const browserAutoPrompt = `Browser automation (optional desktop tools):
- When browser_navigate/snapshot/click/type are available, they drive an isolated browser on a pre-bound local origin only. They are not the system browser.
- Keep using open_browser for skill confirmation pages that a human must complete; do not click those confirmations via automation.
- Always browser_snapshot before click/type. Refs are valid only for the returned snapshotId.
- If a login wall, CAPTCHA, password field, or file picker appears, stop automating and tell the user to handle it manually this turn.`

// browserAutoRegistry holds per-session Drivers keyed by sessionID+generation.
// Focus changes do not switch ownership — Close must use the entry's id/generation.
type browserAutoRegistry struct {
	mu    sync.Mutex
	byKey map[string]browserautotool.Session
}

func newBrowserAutoRegistry() *browserAutoRegistry {
	return &browserAutoRegistry{byKey: make(map[string]browserautotool.Session)}
}

func browserAutoKey(sessionID, generation string) string {
	return sessionID + "\x00" + generation
}

// Bind returns the Session for this opened instance, creating a Driver lazily.
func (r *browserAutoRegistry) Bind(sessionID, generation, origin string) browserautotool.Session {
	key := browserAutoKey(sessionID, generation)
	r.mu.Lock()
	defer r.mu.Unlock()
	if s, ok := r.byKey[key]; ok {
		return s
	}
	userData := filepath.Join(os.TempDir(), "runcode-pw", sanitizeFilePart(sessionID)+"-"+sanitizeFilePart(generation))
	d := browserautotool.NewDriver(origin, "", "", userData)
	r.byKey[key] = d
	return d
}

// Close tears down the session's browser (idempotent).
func (r *browserAutoRegistry) Close(sessionID, generation string) {
	key := browserAutoKey(sessionID, generation)
	r.mu.Lock()
	s, ok := r.byKey[key]
	if ok {
		delete(r.byKey, key)
	}
	r.mu.Unlock()
	if !ok || s == nil {
		return
	}
	_ = s.Close(context.Background())
}

func sanitizeFilePart(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			out = append(out, r)
		default:
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "x"
	}
	if len(out) > 64 {
		out = out[:64]
	}
	return string(out)
}

func (a *App) ensureBrowserAuto() *browserAutoRegistry {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.browserAuto == nil {
		a.browserAuto = newBrowserAutoRegistry()
	}
	return a.browserAuto
}

// registerBrowserAutoTools appends browser_* ExtraTools when the pilot switch is on.
// Default (env unset) leaves the ExtraTools roster unchanged — required by app_host_test.
//
// OA lock (oapolicy.go) only lists WebSearch/WebFetch: those can egress without a
// user click. browser_* are ClassMutating so every call is prompted like Bash;
// we therefore do not add them to oaEgressTools. If that policy ever gains a
// "silent network" class for automation, revisit this comment.
func (a *App) registerBrowserAutoTools(sctxID, generation string, cfg *engine.Config, opts *engine.Options) {
	enabled, origin, ok := browserAutoConfig()
	if !ok {
		if enabled {
			debugLog("browser auto enabled but origin invalid; tools not registered")
		}
		return
	}
	reg := a.ensureBrowserAuto()
	sess := reg.Bind(sctxID, generation, origin)
	opts.ExtraTools = append(opts.ExtraTools, browserautotool.All(sess)...)
	appendSystemPrompt(cfg, browserAutoPrompt)
}

func (a *App) closeBrowserAuto(sessionID, generation string) {
	if a == nil {
		return
	}
	a.mu.Lock()
	reg := a.browserAuto
	a.mu.Unlock()
	if reg == nil {
		return
	}
	reg.Close(sessionID, generation)
}

// browserAutoResolver adds MetadataNetworkHost for browser_navigate approvals
// without changing open_browser's browserResolver behaviour.
type browserAutoResolver struct{ inner permissions.Resolver }

func (r browserAutoResolver) Resolve(ctx context.Context, req permissions.ResolveRequest) (permissions.Action, error) {
	action, err := r.inner.Resolve(ctx, req)
	if err != nil || req.ToolName != browserautotool.NameNavigate {
		return action, err
	}
	var in struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(req.Input, &in); err != nil {
		return action, fmt.Errorf("%w: %w", permissions.ErrInvalidInput, err)
	}
	u, err := url.Parse(in.URL)
	if err != nil || u.Host == "" {
		return action, fmt.Errorf("%w: invalid url", permissions.ErrInvalidInput)
	}
	if action.Metadata == nil {
		action.Metadata = make(map[string]any)
	}
	action.Metadata[permissions.MetadataNetworkHost] = u.Host
	return action, nil
}
