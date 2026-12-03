// Package apcode holds the files at the root of the repository that are part
// of the program.
package apcode

import _ "embed"

// Version is the content of the file VERSION: the version of ApCode, followed
// by a newline.
//
//go:embed VERSION
var Version string
