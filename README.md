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

All the phases of the [roadmap](ROADMAP.md) are built: the workspace, the code
editor, the git panel, the terminals, and agents that work in the project and
coordinate with each other. It is being tried on real machines and with real
agents: the current version is `1.0.0-beta`, and what changed in each version
is in the [changelog](CHANGELOG.md), also shown in Help, About. The
[user guide](docs/USER_GUIDE.md) is also the
help of the program (`f1`). Unsaved changes are kept as drafts and offered
again after a sudden end of the program.

## Testing status

Version 1.0.0 is not released yet: the beta (`1.0.0-beta`) is being
tried by hand, on top of the automated tests that cover the core packages. What
has been run and what has not:

- Run on Linux: the whole test suite (also with the race detector), the
  benchmarks on a project of 50000 files and a file of 500000 lines, and a
  start of the program in a pseudo terminal.
- Being tried now, with real agents: Claude through the Anthropic Messages API
  (an `http` profile) and through the Agent Client Protocol adapter
  `claude-agent-acp` (a `process` profile). This covers the keys, the login,
  the permissions, the diff review, the terminal, the hand over of tasks and
  the history. Slash commands such as `/compact` are sent to an agent of the
  process kind as plain text, and whether the adapter handles them is part of
  the test; an `http` agent has no such commands.
- Not run yet on real machines: Windows (ConPTY, `cmd.exe`, Credential
  Manager) and macOS (pseudo terminal, Keychain). That code is built and
  checked for every release system, but never executed there.
- Agents of other makers than Anthropic, with an OpenAI compatible service or
  another ACP program, are not tried yet.

Reports of what works or fails on your system are welcome.

## Screenshots

These are captures of the running program, drawn by the test
`TestScreenshots` on a made up project (see
[MEMORY.md](MEMORY.md) for how they are made). The agents in them are
scripted, so the conversations show how the program looks and not what a
particular model would answer.

The main screen: the project bar at the top, the folder tree on the left, the
code editor with tabs in the center, and the git panel on the right, with the
menu of the operations, the branch, the changes, the untracked files, the
branches and the history. At the bottom, two agents side by side (the first has finished a task
and shows the tools it used, the second is working on a task handed over by the
first), and below them a terminal that uses the whole width. The status bar
lists the main shortcuts.

![Main screen, blue theme](docs/screenshots/main-blue.png)

The same screen with the black theme. Themes are switched at runtime.

![Main screen, black theme](docs/screenshots/main-black.png)

A change that an agent proposes, shown as a difference to apply or reject. A
file is written only after Apply.

![Review of a change](docs/screenshots/review.png)

The profile of an agent, in the settings: its backend and protocol, the model,
the name of the variable that holds the key (the key itself is never kept in a
file), the system prompt, what the agent may do, what it does when its usage
limit is reached, and its limits.

![Profile of an agent](docs/screenshots/settings.png)

## Features

What it does:

- Several projects open at the same time, in the project bar
- Folder tree sidebar with file operations
- Git panel: branch, commits to push and to pull, staged and unstaged
  changes, untracked files, diff, commit, push, pull, branches and history
- Code editor with tabs, undo and redo, search and replace, syntax
  highlighting
- One or more AI agents in panels side by side, each with its own profile and
  permissions
- Agents that ask questions through interactive polls, and propose edits
  that you review as a diff before they are applied
- A settings screen for the editor, the appearance, the keybindings and the
  agents
- Blue and black themes, switchable at runtime
- Every section of the screen can be hidden
- Keyboard and mouse support
- Coordination of agents: notes shared by all of them, detection of conflicts on files, tasks handed over with the approval of the user, and a log of the activity
- Conversations kept for each project and agents reopened with the session, with a History window
- Keys for the agents from an environment variable, the key store of the system or a window that asks (never written in a file)
- Tools for the agents, with permissions of deny, ask or allow: read and search files, edits shown as a diff to apply or reject, commands that wait for approval, git, and questions to the user
- Integrated terminal panels in a full-width row below the agents, with a real terminal emulator
- Interface in English, with language packs: Italian is the first one

## Requirements

- [Go](https://go.dev/dl/) 1.26 or later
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
git clone https://github.com/aptecstudio/ApCode.git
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
go build -ldflags "-X github.com/aptecstudio/apcode/internal/version.Version=1.0.0-dev" -o apcode ./cmd/apcode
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
window, with the sections General, Editor, Appearance, Keybindings, Git and
Agents. A project can only change the options of the editor.

A value that is not valid is replaced by the usual one when the file is read,
and ApCode says which one it was. Keys, passwords and tokens are never kept in
the settings: an agent profile names the environment variable that holds its
key (`credentials_env`), and a key written in the file is reported and never
read or written back.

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
| `internal/agent` | The agent interface, its events and conversations |
| `internal/activity` | The log of what the agents of a project did |
| `internal/history` | Saved conversations of the agents, in the folder of the user |
| `internal/acp` | The process backend: command line agents with the Agent Client Protocol over stdio |
| `internal/llm` | The HTTP backends: Anthropic Messages and OpenAI compatible Chat Completions, with streaming and tools |
| `internal/secrets` | Keys of the agents: the key store of the system, with a copy in memory for the session |
| `internal/tools` | The tools of the agents: files, search, edits, commands, git, polls |
| `internal/i18n` | Texts of the interface, languages and language packs |
| `internal/app` | Main screen, projects, folder tree and open files |
| `internal/editor` | The code editor widget |
| `internal/buffer` | Piece table text buffer |
| `internal/textfile` | Encodings, line endings and saving |
| `internal/syntax` | Syntax highlighting |
| `internal/files` | Create, rename, move, delete and trash |
| `internal/git` | Repository state and changes, through the git executable |
| `internal/settings` | The configuration model: user and project settings, agent profiles |
| `internal/state` | Reading and writing settings, sessions, drafts and the trash |
| `internal/ui` | Widgets, layout, menus, dialogs and polls |
| `internal/theme` | The built-in themes, by color role |
| `internal/keymap` | Registry of the keyboard shortcuts |
| `locales` | Language packs, installed from the settings |
| `docs/logo` | The icon in every size and format |
| `docs/screenshots` | Images used in this file |

## Releases

Prebuilt binaries for Windows, Linux and macOS, on `amd64` and `arm64`, are
published on [GitHub Releases](https://github.com/aptecstudio/ApCode/releases)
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
