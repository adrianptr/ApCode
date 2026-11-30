// Package version holds the build information of ApCode.
package version

// Version is the ApCode version. It is set at build time with
// -ldflags "-X github.com/aptecstudio/apcode/internal/version.Version=...".
var Version = "0.0.0-dev"

// Name is the product name shown to the user.
const Name = "ApCode"

// String returns the product name followed by its version.
func String() string {
	return Name + " " + Version
}
