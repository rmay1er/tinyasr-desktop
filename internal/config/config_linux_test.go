package config

import "testing"

func TestDefaultLang(t *testing.T) {
	for locale, want := range map[string]string{"ru_RU.UTF-8": "ru", "uk_UA.UTF-8": "uk", "en_US.UTF-8": "en", "ar_YE.UTF-8": "en", "C": "en", "": "en"} {
		t.Setenv("LC_ALL", "")
		t.Setenv("LC_MESSAGES", "")
		t.Setenv("LANG", locale)
		if got := DefaultLang(); got != want {
			t.Errorf("%q: %q, want %q", locale, got, want)
		}
	}
}

func TestSaveAndLoad(t *testing.T) {
	dir := t.TempDir() + "/new"
	want := Config{Keys: []uint16{DefaultKey}, Lang: "uk", Mode: ModePreview, Paste: "ctrl-v"}
	if err := Save(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(dir)
	if err != nil || got.Lang != want.Lang || got.Mode != want.Mode || got.Paste != want.Paste {
		t.Fatalf("%+v, %v", got, err)
	}
}
