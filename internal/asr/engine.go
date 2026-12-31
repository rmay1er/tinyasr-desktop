package asr

import (
	"errors"
	"os"
	"path/filepath"
)

// EngineDir returns the folder inside the app with tasr-bin and models.
func EngineDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	// The tinyasr command is a link, the resources are next to the real binary.
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return "", err
	}
	dir := engineFolder(exe)
	if _, err := os.Stat(filepath.Join(dir, "tasr-bin")); err != nil {
		return "", errors.New("the speech engine is missing from the app, rebuild it: ./engine/build.sh && mygo build")
	}
	return dir, nil
}
