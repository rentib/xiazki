// Package web holds the templates and the static files served under /static.
package web

import "embed"

// Static is web/static, embedded so the binary ships without any files beside it.
//
//go:embed static
var Static embed.FS
