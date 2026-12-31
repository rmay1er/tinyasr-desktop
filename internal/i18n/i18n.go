// Package i18n chooses the interface language: Russian or English.
package i18n

// Russian is set once at the start from the system language.
var Russian bool

// T returns the string in the interface language.
func T(ru, en string) string {
	if Russian {
		return ru
	}
	return en
}
