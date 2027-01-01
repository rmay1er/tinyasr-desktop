package paste

import (
	"context"
	"slices"
	"testing"

	"tinyasr-desktop/internal/portal/portaltest"
)

// setup replaces the clipboard and the active app.
func setup(t *testing.T, clip, app string) (*portaltest.Portal, *[]string) {
	t.Helper()
	p := portaltest.New(t)
	Init(t.TempDir())
	written := &[]string{}
	readClipboard = func() string { return clip }
	writeClipboard = func(s string) error { *written = append(*written, s); return nil }
	currentApp = func() string { return app }
	latinLayout = func() bool { return true }
	t.Cleanup(func() {
		readClipboard, writeClipboard, currentApp, latinLayout = systemRead, systemWrite, activeApp, systemLatinLayout
	})
	return p, written
}

var (
	ctrlV      = []portaltest.Key{{Sym: keysymControl, State: 1}, {Sym: keysymV, State: 1}, {Sym: keysymV}, {Sym: keysymControl}}
	ctrlShiftV = []portaltest.Key{{Sym: keysymControl, State: 1}, {Sym: keysymShift, State: 1}, {Sym: keysymShiftV, State: 1},
		{Sym: keysymShiftV}, {Sym: keysymShift}, {Sym: keysymControl}}
)

func TestKeys(t *testing.T) {
	for _, c := range []struct {
		name, keys, app string
		want            []portaltest.Key
	}{
		{"a normal app", KeysAuto, "Firefox", ctrlV},
		{"a terminal", KeysAuto, "ptyxis", ctrlShiftV},
		{"an unknown app", KeysAuto, "", ctrlV},
		{"always Ctrl+V", KeysPlain, "ptyxis", ctrlV},
		{"always Ctrl+Shift+V", KeysShift, "Firefox", ctrlShiftV},
	} {
		t.Run(c.name, func(t *testing.T) {
			p, written := setup(t, "старое", c.app)
			if err := Text("привет", c.keys); err != nil {
				t.Fatal(err)
			}
			p.Do(func() {
				if !slices.Equal(p.Keys, c.want) {
					t.Errorf("keys %v, want %v", p.Keys, c.want)
				}
				if len(p.Closed) != 1 {
					t.Errorf("the input session is not closed: %v", p.Closed)
				}
			})
			if !slices.Equal(*written, []string{"привет", "старое"}) {
				t.Errorf("clipboard: %q", *written)
			}
		})
	}
}

// The permission is asked for once: then every session presents the token of the previous one.
func TestPermissionIsRemembered(t *testing.T) {
	p, _ := setup(t, "", "")
	for range 2 { // the second time there is nothing to ask
		if err := Prepare(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := Text("x", KeysPlain); err != nil {
			t.Fatal(err)
		}
	}
	p.Do(func() {
		if want := []string{"", "token-1", "token-2"}; !slices.Equal(p.Tokens, want) {
			t.Errorf("tokens %q, want %q", p.Tokens, want)
		}
	})
}

// The editor erases only the tail that differs and pastes only what is new.
func TestEditor(t *testing.T) {
	p, written := setup(t, "старое", "Firefox")
	e, err := Edit(KeysAuto)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"привет мир", "привет мир", "привет, мир"} {
		if err := e.Set(text); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	backspace := []portaltest.Key{{Sym: keysymBackspace, State: 1}, {Sym: keysymBackspace}}
	want := slices.Concat(ctrlV, slices.Repeat(backspace, 4), ctrlV)
	p.Do(func() {
		if !slices.Equal(p.Keys, want) {
			t.Errorf("keys %v, want %v", p.Keys, want)
		}
		if len(p.Closed) != 1 {
			t.Errorf("the input session is not closed: %v", p.Closed)
		}
	})
	if !slices.Equal(*written, []string{"привет мир", ", мир", "старое"}) {
		t.Errorf("clipboard: %q", *written)
	}
}

// Nothing is erased or pasted in another window.
func TestEditorStopsInAnotherApp(t *testing.T) {
	p, _ := setup(t, "", "Firefox")
	e, err := Edit(KeysAuto)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if err := e.Set("раз"); err != nil {
		t.Fatal(err)
	}
	currentApp = func() string { return "ptyxis" }
	if err := e.Set("два"); err != ErrMoved {
		t.Errorf("got %v", err)
	}
	p.Do(func() {
		if !slices.Equal(p.Keys, ctrlV) {
			t.Errorf("unexpected keys: %v", p.Keys)
		}
	})
}

func TestDeniedKeepsText(t *testing.T) {
	p, written := setup(t, "старое", "")
	p.Do(func() { p.Deny = true })
	if err := Text("привет", KeysPlain); err == nil {
		t.Fatal("want an error")
	}
	if !slices.Equal(*written, []string{"привет"}) {
		t.Errorf("the text must stay in the clipboard: %q", *written)
	}
}

func TestIsTerminal(t *testing.T) {
	for app, want := range map[string]bool{
		"ptyxis": true, "org.gnome.Ptyxis": true, "gnome-terminal-server": true, "/usr/bin/kitty": true, "Konsole": true,
		"Firefox": false, "org.gnome.TextEditor": false, "": false, "footnotes": false,
	} {
		if got := isTerminal(app); got != want {
			t.Errorf("isTerminal(%q) = %v", app, got)
		}
	}
}

// When the active app is unknown, the one from the start of the recording counts.
func TestKeysWithoutAnAnswer(t *testing.T) {
	p, _ := setup(t, "", "ptyxis")
	startedIn.Store("ptyxis")
	t.Cleanup(func() { startedIn.Store("") })
	currentApp = func() string { return "" }
	if err := Text("hello", KeysAuto); err != nil {
		t.Fatal(err)
	}
	p.Do(func() {
		if !slices.Equal(p.Keys, ctrlShiftV) {
			t.Errorf("keys %v, want %v", p.Keys, ctrlShiftV)
		}
	})
}
