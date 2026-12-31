package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The extension is installed and removed without touching the others.
func TestExtensionCommand(t *testing.T) {
	if _, err := exec.LookPath("gsettings"); err != nil || exec.Command("gsettings", "get", "org.gnome.shell", "enabled-extensions").Run() != nil {
		t.Skip("GNOME settings are required")
	}
	// A separate settings folder: the real ones stay as they are.
	home := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("GSETTINGS_BACKEND", "keyfile")
	enabled := func() string {
		out, err := exec.Command("gsettings", "get", "org.gnome.shell", "enabled-extensions").Output()
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(out))
	}
	if err := exec.Command("gsettings", "set", "org.gnome.shell", "enabled-extensions", "['other@x']").Run(); err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second time is an update
		if err := extensionCommand([]string{"install"}, &strings.Builder{}); err != nil {
			t.Fatal(err)
		}
	}
	if got := enabled(); got != "['other@x', '"+extensionID+"']" {
		t.Errorf("enabled: %s", got)
	}
	dir, _ := extensionDir()
	if _, err := os.Stat(filepath.Join(dir, "extension.js")); err != nil {
		t.Error(err)
	}
	if err := extensionCommand([]string{"remove"}, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if got := enabled(); got != "['other@x']" {
		t.Errorf("enabled: %s", got)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("the folder is still there: %v", err)
	}
}
