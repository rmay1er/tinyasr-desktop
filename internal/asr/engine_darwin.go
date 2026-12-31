package asr

import "path/filepath"

// engineFolder — папка ресурсов по пути к бинарнику.
func engineFolder(exe string) string { return filepath.Join(filepath.Dir(exe), "..", "Resources") }
