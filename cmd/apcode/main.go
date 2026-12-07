// Command apcode starts the ApCode multi-agent IDE.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/adrianptr/apcode/internal/app"
	"github.com/adrianptr/apcode/internal/bridge"
	"github.com/adrianptr/apcode/internal/i18n"
	"github.com/adrianptr/apcode/internal/mcp"
	"github.com/adrianptr/apcode/internal/state"
	"github.com/adrianptr/apcode/internal/version"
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
	// The command line agents run these to reach the ApCode that started them.
	if len(args) > 1 && args[1] == "--socket" && (args[0] == "mcp" || args[0] == "hook") {
		return helper(args[0], args[1:], os.Stdin, stdout, stderr)
	}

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

	if err := start(fs.Args(), *lang); err != nil {
		fmt.Fprintln(stderr, "apcode:", err)
		return 1
	}
	return 0
}

// helper is the MCP server of an agent, or one of its hooks.
func helper(name string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("apcode "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	socket := fs.String("socket", "", "socket of the running ApCode")
	agent := fs.String("agent", "", "token of the agent")
	event := fs.String("event", "", "what the agent signals: done or busy")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	call := func(r bridge.Request) (string, error) {
		r.Agent = *agent
		return bridge.Call(*socket, r)
	}
	if name == "mcp" {
		if err := mcp.Serve(stdin, stdout, version.String(), call); err != nil {
			fmt.Fprintln(stderr, "apcode:", err)
			return 1
		}
		return 0
	}
	// A hook must never disturb the agent: it fails in silence, and prints an
	// empty object, which means that it has nothing to say.
	if *event == bridge.OpDone || *event == bridge.OpBusy {
		call(bridge.Request{Op: *event})
	}
	fmt.Fprintln(stdout, "{}")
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
