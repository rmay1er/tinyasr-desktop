package desktop

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"

	"tinyasr-desktop/internal/asr"
	"tinyasr-desktop/internal/config"
	"tinyasr-desktop/internal/models"
)

func TestLanguageView(t *testing.T) {
	a := &app{dir: t.TempDir(), panel: newPanel(config.Config{Lang: "en"})}
	m := &a.panel.languages
	m.open.Set(true)
	m.query.Set("german")
	view := ui.NewTester(a.languageView, panelW, 520)
	defer view.Close()
	view.Frame()
	if !view.HasText("Install 32 MB") || view.HasText("French") {
		t.Fatal(view.Texts())
	}
	path := models.Path("", a.dir, "de")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("pack"), 0600); err != nil {
		t.Fatal(err)
	}
	m.revision.Set(1)
	view.Frame()
	if err := view.Click("Use German"); err != nil {
		t.Fatal(err, view.Texts())
	}
	view.Frame()
	if a.panel.lang.Peek() != "de" || m.open.Peek() {
		t.Fatal(view.Texts())
	}
	m.query.Set("french")
	view.Frame()
	if view.HasText("Remove") || !found(view, "Use French") {
		t.Fatal(view.Texts())
	}
	a.panel.lang.Set("en")
	view.Frame()
	if err := view.Click("Remove"); err != nil {
		t.Fatal(err, view.Texts())
	}
	view.Frame()
	if !view.HasText("fr, de") || !models.Installed(a.dir, "de") {
		t.Fatal(view.Texts())
	}
	if err := view.Click("Remove pack"); err != nil {
		t.Fatal(err, view.Texts())
	}
	view.Frame()
	if models.Installed(a.dir, "de") || !view.HasText("Install 32 MB") {
		t.Fatal(view.Texts())
	}
}

// Exercise the actual compressed pack and offline engine without touching user data.
func TestOfficialPack(t *testing.T) {
	if os.Getenv("TINYASR_TEST_DOWNLOAD") != "1" {
		t.Skip("opt in to a real Arabic model download")
	}
	engine := filepath.Join("..", "..", "resources", runtime.GOOS+"-"+runtime.GOARCH)
	if _, err := os.Stat(filepath.Join(engine, "tasr-bin")); err != nil {
		t.Fatal("build the engine first with ./engine/build.sh")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	dir, err := config.Dir()
	if err != nil {
		t.Fatal(err)
	}
	if err := models.Install(t.Context(), dir, "ar", func(int) {}); err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{"ar", "ar-EG", "ar-YE"} {
		session, err := asr.Start(engine, code, nil)
		if err != nil {
			t.Fatal(err)
		}
		session.Push(make([]float32, 16000))
		if _, err = session.Finish(); err != nil {
			t.Fatal(code, err)
		}
	}
}

func found(view *ui.Tester, label string) bool {
	_, ok := view.Find(label)
	return ok
}
