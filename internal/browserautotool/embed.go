package browserautotool

import "embed"

// Embedded sidecar sources shipped inside the desktop binary. node_modules is
// NOT embedded — EnsureSidecar runs npm ci into a writable install dir when
// missing (EXE-adjacent bundle preferred when already present).
//
//go:embed sidecar/server.mjs sidecar/package.json sidecar/package-lock.json
var sidecarEmbed embed.FS
