// Package web bundles the HTML templates and static files into the compiled
// binary. The app then works no matter which folder it is started from, and a
// serverless host (Vercel) needs no extra files next to the binary.
package web

import "embed"

//go:embed templates/*.html
var Templates embed.FS

//go:embed static
var Static embed.FS
