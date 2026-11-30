package browserautotool

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// Session is one isolated browser automation instance (one sidecar process).
// Implementations must be safe for serial use from a single turn; IsConcurrencySafe
// on the tools is false, so the engine will not parallelize them.
type Session interface {
	// BoundOrigin returns the pilot origin (scheme://host[:port]) this session may touch.
	BoundOrigin() string
	Navigate(ctx context.Context, rawURL string) (NavigateResult, error)
	Snapshot(ctx context.Context, maxNodes int) (SnapshotResult, error)
	Click(ctx context.Context, snapshotID, ref string) error
	Type(ctx context.Context, snapshotID, ref, text string, clear bool) (TypeResult, error)
	Close(ctx context.Context) error
}

// NavigateResult is returned after a successful navigation.
type NavigateResult struct {
	URL   string
	Title string
}

// SnapshotNode is one interactive element in a snapshot.
type SnapshotNode struct {
	Ref     string
	Role    string
	Name    string
	Value   string
	Enabled bool
	Kind    string // password | file | textbox | …
}

// SnapshotResult is a ref-bearing page observation.
type SnapshotResult struct {
	SnapshotID string
	URL        string
	Title      string
	Truncated  bool
	BodyText   string
	Nodes      []SnapshotNode
}

// TypeResult must never carry the typed plaintext back to the model.
type TypeResult struct {
	TypedChars int
}

// Error codes stable for mapping (match sidecar-协议.md).
const (
	CodeOriginDenied         = "ORIGIN_DENIED"
	CodeStaleRef             = "STALE_REF"
	CodeNotFound             = "NOT_FOUND"
	CodeNotUnique            = "NOT_UNIQUE"
	CodeUnsupportedControl   = "UNSUPPORTED_CONTROL"
	CodeTimeout              = "TIMEOUT"
	CodeCancelled            = "CANCELLED"
	CodeDependency           = "DEPENDENCY"
	CodeInternal             = "INTERNAL"
)

// Error is a coded automation failure.
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Code == "" {
		return e.Message
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func coded(code, msg string) error {
	return &Error{Code: code, Message: msg}
}

// AllowURL reports whether rawURL is http(s) under bound origin's host:port.
func AllowURL(boundOrigin, rawURL string) error {
	bound, err := url.Parse(strings.TrimSpace(boundOrigin))
	if err != nil || bound.Scheme == "" || bound.Host == "" {
		return coded(CodeOriginDenied, "绑定来源无效，拒绝导航")
	}
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return coded(CodeOriginDenied, "无效 URL："+rawURL)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return coded(CodeOriginDenied, "只允许 http/https，拒绝 "+u.Scheme)
	}
	if u.User != nil {
		return coded(CodeOriginDenied, "URL 不得包含嵌入式凭据")
	}
	if strings.EqualFold(u.Host, bound.Host) && strings.EqualFold(u.Scheme, bound.Scheme) {
		return nil
	}
	return coded(CodeOriginDenied, fmt.Sprintf("只允许已绑定的试点来源 %s://%s，拒绝 %s", bound.Scheme, bound.Host, rawURL))
}
