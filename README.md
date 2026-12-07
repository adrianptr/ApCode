<p align="center">
  <img src="docs/logo/png/icon-256.png" alt="ApCode" width="96">
</p>

<h1 align="center">ApCode</h1>

<p align="center">
  A multi-agent IDE with a text user interface, for any terminal.
</p>

---

ApCode is a code editor where one or more AI agents work side by side with
you, inside a text user interface. It runs in any terminal emulator and in
native consoles on Windows, Linux and macOS, as a single binary with almost no
dependencies.

The agents are the official command line programs of their makers (Claude
Code, Codex, Gemini CLI, GitHub Copilot CLI and OpenCode, or any command of
yours), each running in a terminal inside ApCode. They keep their own login,
permissions, changes review and history. ApCode adds a way for them to talk to
each other.

The current version is `1.0.0-beta`, and what changed in each version is in the
[changelog](CHANGELOG.md), also shown in Help, About. The
[user guide](docs/USER_GUIDE.md) is also the help of the program (`f1`).
Unsaved changes are kept as drafts and offered again after a sudden end of the
program.

## Testing status

Version 1.0.0 is not released yet. What has been run and what has not:

- Run on Linux: the whole test suite, and the exchange of messages between two
  stand-in programs that use the MCP server and the hooks as ApCode gives them.
- Not run yet with the real command line agents. How each one takes the MCP
  server, signals the end of a turn and resumes a conversation comes from its
  documentation, and may need changes when tried.
- Not run yet on real machines: Windows and macOS. That code is built and
  checked for every release system, but never executed there.

Reports of what works or fails on your system are welcome.

## Talking between agents

ApCode gives each of the five programs an MCP server for the current run only,
without changing your settings or the files of the project. With it an agent
can list the others of the project, send them a message, and read or replace
the shared notes in `.apcode/context.md`.

A message is typed in the terminal of the receiving agent, followed by enter.
Because that enter could answer a question of the program, ApCode types by
itself only after the agent signalled the end of its turn. Otherwise a window
asks you first.

| Agent | Signals the end of a turn | A message is delivered |
| --- | --- | --- |
| Claude Code | Yes, with hooks | By itself |
| Codex | Yes, with `notify`, which replaces yours for the run | By itself |
| Gemini CLI | Yes, with hooks, unless your system has its own Gemini settings | By itself |
| GitHub Copilot CLI | No | After you confirm |
| OpenCode | No | After you confirm |

The tools that list agents, send messages and read the notes are allowed in
advance for Claude Code, Codex and Copilot CLI. Writing the notes always follows
the permissions of the program.

## Screenshots

These are captures of the running program, drawn by the test
`TestScreenshots` on a made up project (see
[MEMORY.md](MEMORY.md) for how they are made). The agents in them are
scripted, so the conversations show how the program looks and not what a
particular model would answer.

The main screen, with the black theme: the project bar at the top, the folder
tree on the left, the code editor with tabs in the center, and the git panel on
the right. At the bottom, two agents side by side, and below them a terminal
that uses the whole width. The status bar lists the main shortcuts.

![Main screen, black theme](docs/screenshots/main-black.png)

The same screen with the blue theme. Themes are switched at runtime.

![Main screen, blue theme](docs/screenshots/main-blue.png)

A message from one agent to another that waits for you to deliver it.

![Message between agents](docs/screenshots/message.png)

The agents in the settings: the five known programs, and the commands that you
add.

![Agents in the settings](docs/screenshots/settings.png)

## Features

What it does:

- Several projects open at the same time, in the project bar
- Folder tree sidebar with file operations
- Git panel: branch, commits to push and to pull, staged and unstaged
  changes, untracked files, diff, commit, push, pull, branches and history
- Code editor with tabs, undo and redo, search and replace, syntax
  highlighting
- Official command line agents in panels side by side, from one to many, with
  a real terminal emulator
- Agents of a project that send messages to each other and share notes
- Agents started again with the project, resuming their last conversation
- A settings screen for the editor, the appearance, the keybindings, git, the
  terminal and the agents
- Black and blue themes, switchable at runtime
- Every section of the screen can be hidden
- Keyboard and mouse support
- Integrated terminal panels in a full-width row below the agents
- Interface in English, with language packs: Italian is the first one

## Requirements

- [Go](https://go.dev/dl/) 1.26 or later
- The command line agents that you want to use, installed and logged in
- Git, also used at runtime by the git panel (optional: without it, the rest
  of ApCode works normally)
- Windows, Linux or macOS, with any terminal emulator or the native console

## Dependencies

ApCode uses as few dependencies as possible: it is built on the Go standard
library, and its text user interface framework is part of the project.

The only third-party modules, used by the terminal layer, are maintained by
the Go project:

| Module | Purpose |
| --- | --- |
| `golang.org/x/sys` | Console and terminal system calls on every platform |
| `golang.org/x/term` | Raw mode and terminal size |

## Build and run

```sh
git clone https://github.com/adrianptr/ApCode.git
cd ApCode
go build -o apcode ./cmd/apcode
./apcode
```

Each argument is a folder to open as a project; with none, the current folder
is opened. Press `f1` for the help and the shortcuts, and `ctrl+q` to quit.

On Windows the binary is `apcode.exe`:

```sh
go build -o apcode.exe ./cmd/apcode
.\apcode.exe --version
```

To try the terminal layer (keys, mouse, paste, resizing and colors), run the
development tool, and quit it with `ctrl+q`:

```sh
go run ./cmd/termdemo
```

To try the widgets of the interface (menus, dialogs, polls, themes and
resizable panes), run the other development tool:

```sh
go run ./cmd/uidemo
```

You can also run ApCode without building a binary:

```sh
go run ./cmd/apcode --version
```

Other commands, all run from the repository root:

| Command | What it does |
| --- | --- |
| `go test ./...` | Runs all the tests |
| `go vet ./...` | Reports suspicious code |
| `gofmt -l .` | Lists the files that are not formatted (the output must be empty) |
| `gofmt -w .` | Formats all the files |
| `go run ./cmd/devtool guide` | Writes `docs/USER_GUIDE.md` from the help of the program |
| `go run ./cmd/devtool changelog` | Writes `CHANGELOG.md` from the changelog of the program |
| `go test -run X -bench Large ./internal/app` | Measures the program on a project of 50000 files and a file of 500000 lines |
| `go build ./cmd/apcode` | Builds the binary for the current system |

To run all the checks, and also vet the code for every release system:

```sh
go run ./cmd/devtool check
```

### Cross-compiling

Go builds for other systems from any system. For example, from Linux or
macOS:

```sh
GOOS=windows GOARCH=amd64 go build -o apcode.exe ./cmd/apcode
GOOS=darwin GOARCH=arm64 go build -o apcode ./cmd/apcode
GOOS=linux GOARCH=arm64 go build -o apcode ./cmd/apcode
```

### Version

The version is written in the file `VERSION` at the root of the repository,
and the program includes it. The release archives must have the same version.
A build can still set another one:

```sh
go build -ldflags "-X github.com/adrianptr/apcode/internal/version.Version=1.0.0-dev" -o apcode ./cmd/apcode
```

A new version changes `VERSION` and adds its entry at the top of the changelog
in `internal/version/changelog.go`; then `go run ./cmd/devtool changelog`
writes [CHANGELOG.md](CHANGELOG.md). A test checks that the two agree.

## Languages

English is built into the program. Other languages are packs, JSON files
named after the language: the folder `locales/` of this repository has the
Italian one, `it.json`, and the release archives include it too.

ApCode uses the language of the system. Choose another one, or install a pack,
in Settings, Language: Install asks for the path of a pack file and copies it
to the `locales/` folder of the settings of ApCode. To use a language for one
run only:

```sh
apcode --lang it
```

A pack lists the text of each key, as in `internal/i18n/en.json`, which is the
template to copy for a new language. A text that a pack lacks is shown in
English.

## Configuration

The settings of the user are in `config.json` inside the configuration folder
of ApCode (`os.UserConfigDir()/apcode/`), and those of a project in
`.apcode/config.json` inside it. Press `f9` to change them in the settings
window, with the sections General, Editor, Appearance, Keybindings, Git,
Terminal and Agents. A project can only change the options of the editor.

A value that is not valid is replaced by the usual one when the file is read,
and ApCode says which one it was. ApCode holds no key or password: each command
line agent takes care of its own login.

## Project layout

| Path | Content |
| --- | --- |
| `apcode.go`, `VERSION` | The version of the program, included in it |
| `CHANGELOG.md` | What changed in each version, generated |
| `cmd/apcode` | Program entry point |
| `cmd/termdemo` | Development tool to test the terminal layer |
| `cmd/uidemo` | Development tool to try the widgets |
| `cmd/devtool` | Development tool for checks and release archives |
| `internal` | All the packages of ApCode, not importable by other modules |
| `internal/term` | Raw mode, screen setup, events and restore |
| `internal/input` | Input events and escape sequence decoder |
| `internal/screen` | Colors, cell buffer and renderer |
| `internal/width` | Cell width of Unicode characters |
| `internal/vt` | Terminal emulator: escape sequences, screen grid and keys |
| `internal/pty` | Programs in a pseudo terminal: Linux, macOS and ConPTY on Windows |
| `internal/cli` | The known command line agents: how each one is started |
| `internal/mcp` | The MCP server that lets the agents talk |
| `internal/bridge` | The local socket between ApCode and the programs of the agents |
| `internal/notes` | The notes of a project, shared by the agents |
| `internal/i18n` | Texts of the interface, languages and language packs |
| `internal/app` | Main screen, projects, folder tree and open files |
| `internal/editor` | The code editor widget |
| `internal/buffer` | Piece table text buffer |
| `internal/textfile` | Encodings, line endings and saving |
| `internal/syntax` | Syntax highlighting |
| `internal/files` | Create, rename, move, delete and trash |
| `internal/git` | Repository state and changes, through the git executable |
| `internal/settings` | The configuration model: user and project settings |
| `internal/state` | Reading and writing settings, sessions, drafts and the trash |
| `internal/ui` | Widgets, layout, menus, dialogs and polls |
| `internal/theme` | The built-in themes, by color role |
| `internal/keymap` | Registry of the keyboard shortcuts |
| `locales` | Language packs, installed from the settings |
| `docs/logo` | The icon in every size and format |
| `docs/screenshots` | Images used in this file |

## Releases

Prebuilt binaries for Windows, Linux and macOS, on `amd64` and `arm64`, are
published on [GitHub Releases](https://github.com/adrianptr/ApCode/releases)
with a `checksums.txt` file. Version `1.0.0` will be the first stable release,
after the beta.

The archives are built on the maintainer's machine, from a clean working tree
at the release tag, and then uploaded to the release:

```sh
go run ./cmd/devtool release 1.0.0-beta
```

The version given must be the one in `VERSION`.

The files to upload are written to `dist/`.

## Contributing

Before changing the code, read the project documents below. In short: work on
`main`, keep everything in the repository in English, follow `gofmt` and
`go vet`, keep dependencies to the ones listed above, and record every
decision in [MEMORY.md](MEMORY.md).

## Development documentation

- [AGENTS.md](AGENTS.md): rules for AI agents
- [ROADMAP.md](ROADMAP.md): phases and progress
- [MEMORY.md](MEMORY.md): choices and conventions
- [docs/logo](docs/logo/README.md): the icon

## License

Copyright (C) 2026 Adriano Calogero Patrizio.

ApCode is free software, released under the
[GNU General Public License v3.0](LICENSE).
