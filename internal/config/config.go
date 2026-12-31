// Package config хранит настройки: на macOS в ~/Library/Application Support/tinyasr-desktop,
// в Linux в ~/.config/tinyasr-desktop.
package config

import (
	"cmp"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// DefaultKey — keycode правого ⌘.
const DefaultKey = 54

// Режимы работы.
const (
	ModeNormal  = "normal"  // волна, вставка после отпускания
	ModePreview = "preview" // черновые слова в поп-овере, вставка после отпускания
	ModeWords   = "words"   // черновик печатается в поле и исправляется на ходу
)

type Config struct {
	Keys []uint16 `json:"keys"` // коды клавиш, которые надо держать вместе
	Lang string   `json:"lang"`
	Mode string   `json:"mode"`
	// Paste — чем вставлять текст в Linux: пусто (само), ctrl-v или ctrl-shift-v.
	Paste string `json:"paste,omitempty"`
	// NoUpdates — не проверять обновления самим, только по кнопке.
	NoUpdates bool   `json:"noUpdates,omitempty"`
	Key       uint16 `json:"key,omitempty"` // старый формат: одна клавиша
}

// Dir возвращает папку данных приложения.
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
