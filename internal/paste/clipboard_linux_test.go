package paste

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestOptionalClipboard(t *testing.T) {
	const text = "مرحبا\nпривет\n"
	for _, tc := range []struct {
		name, desktop, display             string
		copyTool, pasteTool, fail, helpers bool
	}{
		{"absent", "KDE", "wayland-0", false, false, false, false},
		{"copy only", "KDE", "wayland-0", true, false, false, false},
		{"paste only", "KDE", "wayland-0", false, true, false, false},
		{"GNOME", "ubuntu:GNOME", "wayland-0", true, true, false, false},
		{"X11", "KDE", "", true, true, false, false},
		{"Wayland", "KDE", "wayland-0", true, true, false, true},
		{"broken helpers", "KDE", "wayland-0", true, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("PATH", dir)
			t.Setenv("WAYLAND_DISPLAY", tc.display)
			t.Setenv("XDG_CURRENT_DESKTOP", tc.desktop)
			t.Setenv("CLIP_FILE", filepath.Join(dir, "clipboard"))
			tool := func(name, script string) {
				if tc.fail {
					script = "exit 1"
				}
				if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if tc.copyTool {
				tool("wl-copy", `/bin/cat > "$CLIP_FILE"`)
			}
			if tc.pasteTool {
				tool("wl-paste", `/bin/cat "$CLIP_FILE"`)
			}
			if useWlClipboard() != tc.helpers {
				t.Fatal("unexpected clipboard backend")
			}
			nativeErr := errors.New("native clipboard unavailable")
			err := writeWithFallback(text, func(got string) error {
				if got != text {
					t.Fatalf("native write %q", got)
				}
				return nativeErr
			})
			wantNative := !tc.helpers || tc.fail
			if wantNative && err != nativeErr || !wantNative && err != nil {
				t.Fatalf("write: %v", err)
			}
			usedNative := false
			got := readWithFallback(func() string { usedNative = true; return text })
			if got != text || usedNative != wantNative {
				t.Fatalf("read %q, native=%v", got, usedNative)
			}
		})
	}
}
