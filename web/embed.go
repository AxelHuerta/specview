// Package web holds the static user interface.
//
// The go:embed directive cannot reach parent directories, so it lives next to
// the assets; internal/server/embed.go serves them.
package web

import "embed"

// Static contains the UI files under "static/".
//
//go:embed static
var Static embed.FS
