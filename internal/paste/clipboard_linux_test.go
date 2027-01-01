package paste

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNeedsWlClipboard(t *testing.T) {
	for _, tc := range []struct {
		desktop, display string
		want             bool
	}{
		{"KDE", "wayland-0", true},
		{"KDE", "", false}, // X11
		{"ubuntu:GNOME", "wayland-0", false},
	} {
		t.Setenv("WAYLAND_DISPLAY", tc.display)
		t.Setenv("XDG_CURRENT_DESKTOP", tc.desktop)
		if got := needsWlClipboard(); got != tc.want {
			t.Errorf("%q on %q: %v, want %v", tc.desktop, tc.display, got, tc.want)
		}
	}
}

// Without a working wl-clipboard the write must fail: otherwise the old text would be pasted.
func TestWlClipboard(t *testing.T) {
	const text = "مرحبا\nпривет\n"
	for name, tc := range map[string]struct {
		copyTool, pasteTool string
		works               bool
	}{
		"missing": {"", "", false},
		"broken":  {"exit 1", "exit 1", false},
		"working": {`/bin/cat > "$CLIP_FILE"`, `/bin/cat "$CLIP_FILE"`, true},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			t.Setenv("WAYLAND_DISPLAY", "wayland-0")
			t.Setenv("XDG_CURRENT_DESKTOP", "KDE")
			t.Setenv("CLIP_FILE", filepath.Join(dir, "clipboard"))
			for tool, script := range map[string]string{"wl-copy": tc.copyTool, "wl-paste": tc.pasteTool} {
				if script == "" {
					continue
				}
				if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if err := systemWrite(text); (err == nil) != tc.works {
				t.Fatalf("write: %v", err)
			}
			want := ""
			if tc.works {
				want = text
			}
			if got := systemRead(); got != want {
				t.Fatalf("read %q, want %q", got, want)
			}
		})
	}
}
