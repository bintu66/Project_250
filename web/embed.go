// Package web puts templates and static files inside the binary,
// so it runs from any folder (and on vercel)
package web

import "embed"

//go:embed templates/*.html
var Templates embed.FS

//go:embed static
var Static embed.FS
