// Package gnomeextension — файлы дополнения для GNOME Shell, вшитые в приложение.
package gnomeextension

import "embed"

//go:embed extension.js metadata.json stylesheet.css wave-symbolic.svg
var Files embed.FS
