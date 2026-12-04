// Package web is the embedded preview page. It has no build step.
package web

import "embed"

// Files contains the preview page assets.
//
//go:embed index.html app.js style.css
var Files embed.FS
