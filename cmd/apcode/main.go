// Command apcode starts the ApCode multi-agent IDE.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/aptecstudio/apcode/internal/version"
)

const usage = `usage: apcode [options] [path ...]

Opens each path as a project. With no path, the current directory is opened.

options:
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run parses the arguments and starts the program. It returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("apcode", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprint(fs.Output(), usage)
		fs.PrintDefaults()
	}

	showVersion := fs.Bool("version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		return 2
	}

	if *showVersion {
		fmt.Fprintln(stdout, version.String())
		return 0
	}

	fmt.Fprintln(stderr, "apcode: the user interface is not implemented yet")
	return 1
}
