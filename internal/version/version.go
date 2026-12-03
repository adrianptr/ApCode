// Package version holds the build information of ApCode.
package version

import (
	"strings"

	"github.com/aptecstudio/apcode"
)

// Version is the ApCode version. It comes from the file VERSION at the root of
// the repository, unless it is set at build time with
// -ldflags "-X github.com/aptecstudio/apcode/internal/version.Version=...".
var Version string

func init() {
	if Version == "" {
		Version = File()
	}
}

// File returns the version written in the file VERSION.
func File() string {
	return strings.TrimSpace(apcode.Version)
}

// Name is the product name shown to the user.
const Name = "ApCode"

// String returns the product name followed by its version.
func String() string {
	return Name + " " + Version
}
