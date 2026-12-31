package asr

import (
	"errors"
	"os"
	"path/filepath"
)

// EngineDir — папка с tasr-bin и models внутри приложения.
func EngineDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	// Команда tinyasr — ссылка, ресурсы ищем рядом с настоящим бинарником.
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", err
	}
	dir := engineFolder(exe)
	if _, err := os.Stat(filepath.Join(dir, "tasr-bin")); err != nil {
		return "", errors.New("the speech engine is missing from the app, rebuild it: ./engine/build.sh && mygo build")
	}
	return dir, nil
}
