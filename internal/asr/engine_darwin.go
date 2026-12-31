package asr

import "path/filepath"

// engineFolder returns the resource folder for the path of the binary.
func engineFolder(exe string) string { return filepath.Join(filepath.Dir(exe), "..", "Resources") }
