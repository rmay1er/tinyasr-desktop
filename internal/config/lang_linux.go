package config

import (
	"cmp"
	"os"
)

// DefaultLang is the speech language until the user chooses one: that of the system if the engine knows it.
func DefaultLang() string {
	locale := cmp.Or(os.Getenv("LC_ALL"), os.Getenv("LC_MESSAGES"), os.Getenv("LANG"))
	if len(locale) >= 2 && (locale[:2] == "ru" || locale[:2] == "uk") {
		return locale[:2]
	}
	return "en"
}
