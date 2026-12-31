// Package gnomeextension holds the files of the GNOME Shell extension, embedded into the app.
package gnomeextension

import "embed"

//go:embed extension.js metadata.json stylesheet.css wave-symbolic.svg
var Files embed.FS
