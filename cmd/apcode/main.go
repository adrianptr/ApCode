// Command apcode starts the ApCode multi-agent IDE.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/aptecstudio/apcode/internal/acp"
	"github.com/aptecstudio/apcode/internal/app"
	"github.com/aptecstudio/apcode/internal/i18n"
	"github.com/aptecstudio/apcode/internal/llm"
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
	lang := fs.String("lang", "", "language code for this run, such as it (the language pack must be installed)")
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

	llm.Register()
	acp.Register()
	if err := start(fs.Args(), *lang); err != nil {
		fmt.Fprintln(stderr, "apcode:", err)
		return 1
	}
	return 0
}

// start opens the workspace with the given folders, or the current one. The
// language is the one asked for, or else the one of the settings, or else the
// one of the system.
func start(paths []string, lang string) error {
	store, err := state.Default()
	if err != nil {
		return err
	}
	// A problem with the settings is reported by the program, which reads them
	// again. A language asked for that is not installed stops here.
	config, _, _ := store.Config()
	pack, err := i18n.Choose(i18n.Dir(store.Dir), lang, config.Language)
	if err != nil && lang != "" {
		return err
	}
	i18n.Set(pack)
	if len(paths) == 0 {
		paths = []string{"."}
	}
	a, err := app.New(store, paths)
	if err != nil {
		return err
	}
	return a.Run()
}
