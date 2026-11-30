// Command apcode starts the ApCode multi-agent IDE.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/aptecstudio/apcode/internal/app"
	"github.com/aptecstudio/apcode/internal/state"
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

	if err := start(fs.Args()); err != nil {
		fmt.Fprintln(stderr, "apcode:", err)
		return 1
	}
	return 0
}

// start opens the workspace with the given folders, or the current one.
func start(paths []string) error {
	store, err := state.Default()
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		paths = []string{"."}
	}
	a, err := app.New(store, paths)
	if err != nil {
		return err
	}
	return a.Run()
}
