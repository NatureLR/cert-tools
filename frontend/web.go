package frontend

import "embed"

// Embed only the static assets located in the `static` directory.
//
//go:embed static/*.html static/*.js static/*.css
var FrontendFiles embed.FS
