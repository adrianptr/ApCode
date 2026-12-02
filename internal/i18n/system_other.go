//go:build !windows

package i18n

// systemLanguage returns the language that the system reports without the
// environment. Only Windows has one.
func systemLanguage() string {
	return ""
}
