// Package browserautotool hosts desktop ExtraTools that drive an isolated
// browser via a Node Playwright sidecar.
//
// Sidecar sources live at internal/browserautotool/sidecar/ and are also
// embedded in the binary. EnsureSidecar prefers an EXE-adjacent copy, then
// auto-materializes under <UserConfigDir>/runcode/browser-sidecar and runs
// npm ci when node_modules/playwright is missing.
package browserautotool
