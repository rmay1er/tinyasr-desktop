// Package config stores the settings: in ~/Library/Application Support/tinyasr-desktop on macOS,
// in ~/.config/tinyasr-desktop on Linux.
package config

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// DefaultKey is the keycode of the right ⌘.
const DefaultKey = 54

// Modes.
const (
	ModeNormal  = "normal"  // the wave, inserts after release
	ModePreview = "preview" // draft words in the popover, inserts after release
	ModeWords   = "words"   // types the draft into the field and corrects it on the go
)

type Config struct {
	Keys []uint16 `json:"keys"` // codes of the keys to hold together
	Lang string   `json:"lang"`
	Mode string   `json:"mode"`
	// Paste is how to insert text on Linux: empty (automatic), ctrl-v or ctrl-shift-v.
	Paste string `json:"paste,omitempty"`
	// NoUpdates: check for updates only from the menu, not automatically.
	NoUpdates bool   `json:"noUpdates,omitempty"`
	Key       uint16 `json:"key,omitempty"` // the old format: a single key
}

// Dir returns the data folder of the app.
func Dir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "tinyasr-desktop"), nil
}

func Load(dir string) (Config, error) {
	c := Config{Lang: DefaultLang(), Mode: ModeNormal}
	b, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		c.Keys = []uint16{DefaultKey}
		if errors.Is(err, fs.ErrNotExist) {
			err = nil
		}
		return c, err
	}
	err = json.Unmarshal(b, &c)
	if c.Mode != ModePreview && c.Mode != ModeWords {
		c.Mode = ModeNormal
	}
	if len(c.Keys) == 0 {
		c.Keys = []uint16{cmp.Or(c.Key, DefaultKey)}
	}
	c.Key = 0
	return c, err
}

func Save(dir string, c Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "config.json"), b, 0o600)
}
