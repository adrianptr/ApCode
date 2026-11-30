# Memory

Decisions, conventions and open questions for ApCode. Every entry has a date
and a reason. Do not contradict a recorded decision without asking the human.

## Decisions

### 2026-11-30: language and toolchain

- ApCode is written in Go (minimum version in `go.mod`).
- Reason: a single static binary per platform, native cross-compilation for
  Windows, Linux and macOS, and a rich standard library that keeps
  dependencies close to zero.

### 2026-11-30: dependencies

- The standard library is used whenever possible.
- Allowed third-party modules, to be added only when actually needed:
  - `golang.org/x/sys`: console and terminal system calls on every platform.
  - `golang.org/x/term`: raw mode and terminal size.
- Both are maintained by the Go project. Any other module needs explicit
  consent from the human.

### 2026-11-30: own user interface framework

- ApCode uses its own text user interface framework, in `internal/`. No
  third-party user interface library is used.
- It runs inside any terminal emulator and in native consoles (Linux virtual
  console, Windows console with virtual terminal processing).
- Look: classic text-mode style with solid colors, box-drawing frames, simple
  drop shadows, a menu bar and dialog windows. No glow, gradients, emoji or
  emoticons. No all caps text. Few decorations and badges.
- The default palette uses the 16 standard colors, so it works everywhere.

### 2026-11-30: themes

- Two built-in themes: `blue` (default, blue background) and `black` (black
  background). The user switches between them from the settings and with a
  keyboard shortcut (`ctrl+t` in the mockup), without restarting.
- Both themes share the same roles: menus and dialogs on light gray, status
  bar on cyan, selection on cyan, syntax colors from the 16 standard colors.
  Only the background roles change: screen background, frame title
  background, input field background, and current line (dark blue in `blue`,
  dark gray in `black`).
- Every color in the code is referenced by role through the theme, never
  hard-coded in widgets.

### 2026-11-30: screen layout

- Top: project bar, one entry per open project (multi-project).
- Left: sidebar with the folder tree of the active project. The tree is
  drawn with box-drawing guides (`├──`, `│`, `└──`) in a dim color, folders
  have a `▸` or `▾` marker, a trailing `/` and a bright color, files use the
  normal text color, and a single git status letter (`M`, `?`) is aligned on
  the right. No icons, no emoji.
- Center: code editor with multiple tabs.
- Right: git panel (branch, upstream, staged and unstaged changes, untracked
  files, commit, push, pull, branches, history).
- Bottom: agent panels, side by side, from one to many.
- Last row: status bar with the main navigation shortcuts.
- Every section except the editor and the status bar can be closed or
  reopened.
- A settings screen configures general options, the editor, appearance,
  keybindings, git and agents.

### 2026-11-30: agents

- Agents can ask the human questions through polls: single choice, multiple
  choice, and free answer. Polls are shown as modal dialogs inside the agent
  panel that asked them.
- Agent capabilities are controlled per agent profile: file read, file write,
  command execution, network access, and the approval policy for each.

### 2026-11-30: git integration

- The git panel uses the `git` executable installed on the system, through
  `os/exec`, with machine-readable output such as `status --porcelain=v2`.
- Reason: no third-party library, and the same behavior as the user's own
  git (configuration, credentials, hooks).
- When git is missing, or the project is not a repository, the panel says so
  and the rest of ApCode works normally.
- The git panel opens and closes with `ctrl+g`, and has its own `git` menu.

### 2026-11-30: logo

- Pixel-art icon: "Ap" in a slanted pixel script, pale yellow, above "Code"
  in a plain pixel font, white, on a beveled teal tile. The 16 x 16 version
  shows only "Ap".
- Drawn at 16 x 16 and 32 x 32; larger sizes are exact integer enlargements.
  Files and colors are in `docs/logo`.
- Accepted as a first version: it may be refined later.

### 2026-11-30: documentation images

- `README.md` shows the logo at the top, centered, from
  `docs/logo/png/icon-256.png` at width 96.
- Screenshots live in `docs/screenshots`. Until the interface exists they
  are design mockups, and `README.md` says so.
- Screenshots and mockups never show the names of the maintainer's private
  projects. Use generic example names such as `website` or `notes-api`.

### 2026-11-30: configuration format

- Configuration files use JSON, read with `encoding/json` from the standard
  library.
- Global configuration lives in `os.UserConfigDir()/apcode/`.
- Project configuration lives in `.apcode/` at the project root.
- Secrets such as API keys are never stored in configuration files: profiles
  reference environment variable names instead.

### 2026-11-30: repository layout

- `cmd/apcode/`: the program entry point.
- `internal/`: all packages, not importable by other modules.
- Module path: `github.com/aptecstudio/apcode` (lowercase).

### 2026-11-30: git, versioning and releases

- Work only on `main`.
- At the end of every roadmap phase the human chooses between commit only,
  and commit and push.
- The version stays below `1.0.0` until the roadmap is complete. Version
  `1.0.0` is the first public release.
- The version is injected at build time with
  `-ldflags "-X github.com/aptecstudio/apcode/internal/version.Version=..."`.
- Releases are uploaded to GitHub Releases as archives for `linux`, `darwin`
  and `windows`, on `amd64` and `arm64`, with a `checksums.txt` file.

### 2026-11-30: no GitHub Actions

- GitHub Actions are not used: the workflows were removed. This replaces the
  earlier choice of building releases in a workflow.
- Reason: decision of the human.
- `go run ./cmd/devtool check` runs the checks, and
  `go run ./cmd/devtool release <version>` builds the archives in `dist/`.
  The archives are uploaded to GitHub Releases by hand.
- Consequence: tests run only on the developer's system. The code of the other
  systems is compiled and vetted, but running it needs a real machine.

### 2026-11-30: license

- GNU General Public License v3.0, copyright Adriano Calogero Patrizio.

### 2026-11-30: minimum Go version 1.26

- `go.mod` requires Go 1.26.0, with `golang.org/x/sys` v0.50.0 and
  `golang.org/x/term` v0.48.0.
- Reason: the latest releases of the two allowed modules require it, and the
  human preferred them over keeping Go 1.24.

### 2026-11-30: character widths

- ApCode computes cell widths itself, in `internal/width`. Combining and
  invisible characters come from the `unicode` package; wide characters come
  from a table generated from `EastAsianWidth.txt` by `gen.go` and committed.
- Reason: no new dependency.
- Characters of ambiguous width take one cell. Emoji sequences joined into one
  glyph are not measured as a unit; the renderer repositions the cursor after
  every non-ASCII cell, so a different terminal width cannot shift the rest of
  the line.
- Run `go generate ./internal/width` when the Go toolchain moves to a new
  Unicode version.

### 2026-11-30: terminal layer

- Packages: `internal/term` (modes, events, restore), `internal/input`
  (events and decoder), `internal/screen` (colors, cell buffer, renderer) and
  `internal/width`.
- Mouse reports are always on (buttons, drag and wheel; no plain motion).
  Terminals usually keep their own text selection available with `shift`.
- A lone escape byte is reported as the `esc` key after 50 ms.
- The first termination signal becomes a quit event, so that the program can
  shut down cleanly; a second one restores the terminal and exits.
- Control characters written to the cell buffer are shown as U+FFFD, so that
  file content or command output cannot send escape sequences.
- The Windows console is read with `ReadConsoleInputW`, called directly from
  `kernel32.dll`, and its size is checked every 200 ms.

### 2026-11-30: terminal test program

- `cmd/termdemo` shows input events, colors and wide characters. It is a
  development tool, not part of the releases.
- Reason: chosen by the human over an option of `apcode` and over automated
  tests only.

### 2026-11-30: user interface framework design

- Packages: `internal/ui` (widgets, layout, menus, dialogs, poll, event
  loop), `internal/theme` (color roles) and `internal/keymap` (shortcuts).
- Widgets draw on a canvas and register their area while drawing. Focus order
  is drawing order, and mouse events go to the topmost area. There is no
  separate widget tree to keep in sync.
- A key goes to the focused widget, then to the containers around it, then
  moves the focus (`tab`, `shift+tab`, `up`, `down`), and finally is looked up
  as a shortcut. While a dialog or a menu is open, only shortcuts marked as
  global work.
- Panels and menus use double lines, as in the mockups.
- A poll always offers a free answer and a skip button.
- Controls follow the style of the text mode configuration tools of Linux:
  dialogs and polls use single lines, with a line above the buttons; buttons
  are `<  ok  >` with a highlighted letter that presses them; text fields and
  lists in dialogs are inside single line boxes. The free answer of a poll
  stays on one line. Reason: decision of the human; the mockups still show
  the earlier style.
- A selected radio button is shown as `(*)` and a checked box as `[x]`.
  Reason: decision of the human; the mockups still show the earlier mark.
- With 16 colors there is no dark blue, so the current line of the `blue`
  theme is black there.
- The interface text is in English.

### 2026-11-30: shortcuts that terminals can send

- `f9` opens the settings (the mockup showed `ctrl+,`).
- Tabs change with `alt+right` and `alt+left`, or `ctrl+pgdn` and `ctrl+pgup`
  (the mockup showed `ctrl+tab`).
- Reason: most terminals cannot send the original combinations.

### 2026-11-30: widget test program

- `cmd/uidemo` shows the widgets until the main screen exists. It is a
  development tool, not part of the releases.
- Reason: chosen by the human over showing them in `apcode`.

### 2026-11-30: capitalization of the interface

- Never all caps. Buttons, menus, menu items, window and panel titles, field
  and option labels use Title Case. Messages, questions and poll options use
  sentence case. Key names and status bar hints, including the shortcut list,
  are lowercase. Acronyms such as HTTP keep their usual spelling.
- Reason: decision of the human, replacing the earlier lowercase interface.
  The mockups still show lowercase labels.

### 2026-11-30: workspace

- Packages: `internal/app` (main screen and projects), `internal/files`
  (file operations), `internal/git` (git state) and `internal/state` (project
  settings and sessions).
- The folder tree shows hidden files, never `.git`, and does not follow links
  to folders. Folder letters summarize their content.
- Changes made by other programs are found by reading the disk every two
  seconds and when the terminal gains the focus. Reason: no new dependency.
- Git is run with `core.fsmonitor=false`, so that opening an untrusted
  repository cannot start programs, and without optional locks.
- No file operation replaces an existing file.
- Shortcuts: `ctrl+o` open project, `alt+pgdn` and `alt+pgup` change project,
  `ctrl+b`, `ctrl+g`, `f8` and `f7` show or hide the explorer, git, agents and
  project bar, `alt+shift+arrows` resize, `ctrl+w` closes a tab. In the tree:
  `n`, `f`, `r`, `m` and `delete`.

### 2026-11-30: deleting files

- The confirmation offers `Delete Permanently`, off by default. Without it the
  entry is moved to `os.UserConfigDir()/apcode/trash/`, in a folder of its
  own with `origin.txt` holding the original path. Enter alone cancels.
- Reason: decision of the human.
- The ApCode trash is never emptied automatically, and has no restore command
  yet.

### 2026-11-30: sessions

- Sessions are stored in `os.UserConfigDir()/apcode/sessions/`. The project
  settings can store them in `.apcode/` instead; the choice is written in
  `.apcode/config.json`.
- Reason: decision of the human.
- Paths read from a session are ignored when they leave the project, and a
  `.apcode` that is a link is refused, because both can come with a cloned
  repository.

### 2026-11-30: file preview before the editor

- Until phase 4, files open in tabs as a read only preview, up to 2 MiB.
- Reason: chosen by the human.

### 2026-11-30: code editor

- Packages: `internal/buffer` (piece table), `internal/textfile` (encodings,
  line endings, safe writing), `internal/editor` (the widget) and
  `internal/syntax` (tokenizers).
- Highlighted languages: Go, Markdown, JSON, YAML, shell, HTML, CSS, SCSS,
  JavaScript, TypeScript, C, C++, Rust, Python, PHP, Java, SQL, TOML and INI.
  Reason: decision of the human.
- Tokenizers work line by line. Code embedded in HTML is not highlighted.
- Encodings: UTF-8 with or without BOM, UTF-16 with BOM, and Latin-1 for
  other files. CRLF is kept when every line has it; mixed endings are left as
  they are. Files with a NUL byte are not edited.
- Files up to 64 MiB are edited; highlighting stops above 2 MiB.
- Saving writes a temporary file and renames it over the target, following
  links and refusing read only files.

### 2026-11-30: editor shortcuts

- Desktop style, chosen by the human: `ctrl+s` save, `ctrl+c`, `ctrl+x`,
  `ctrl+v`, `ctrl+z`, `ctrl+y`, `ctrl+a`, `ctrl+f` find, `ctrl+r` replace,
  `ctrl+l` go to line, `f3` and `shift+f3` next and previous match.
- `alt+z` toggles soft wrap, `f6` moves to the next section (because `tab`
  belongs to the editor), `f9` opens the editor settings.
- Copy and cut without a selection take the whole line.

### 2026-11-30: unsaved changes

- Closing a tab, a project or ApCode asks only when there are unsaved
  changes. Modified tabs are marked with `*`.
- Auto Save is an editor setting, off by default. It saves a file about a
  second after the last change, and when the terminal loses the focus.
- A file changed on disk while it has unsaved changes is not touched: saving
  asks whether to overwrite, reload or cancel. Auto Save never overwrites
  such a file nor creates a deleted one.
- Reason: decisions of the human.
- Settings of the user are in `os.UserConfigDir()/apcode/config.json`.

### 2026-11-30: drafts

- Unsaved changes are copied to `os.UserConfigDir()/apcode/drafts/`, readable
  only by the user, every two seconds and when the terminal loses the focus or
  ApCode ends. Texts above 4 MiB are copied at most every 30 seconds.
- Opening a project offers the drafts of its files, to recover or discard.
  Escape recovers. A recovery can be undone, and saving asks first if the file
  changed since the draft was made.
- A draft is removed when the file is saved, undone to the saved text, or its
  changes are discarded.
- Reason: chosen by the human, so that closing the terminal loses nothing.

### 2026-11-30: git panel

- The panel shows the whole repository, also when the project is a folder
  inside it. It is read again every two seconds and on focus.
- In the changes: `s` stage, `u` unstage, `space` either, `a` stage all, `d`
  or `enter` diff, `x` discard, `b` new branch. `enter` on a branch switches
  to it, and on a commit shows it. Diffs open in read only tabs.
- Discarding asks for confirmation and loses the changes: no copy goes to the
  trash. Reason: decision of the human.
- Fetch, push and pull suspend the interface and run in the terminal, so that
  git can ask for passwords; `enter` returns. Commits, merges and rebases do
  the same when commits are signed. Reason: decision of the human.
- Pull fetches, fast-forwards when possible, and otherwise asks to merge,
  rebase or cancel. Reason: decision of the human.
- A branch with no upstream is pushed to `origin`, or to the first remote,
  after a confirmation.
- Conflicts are solved in the editor, then staged and committed. Continuing or
  aborting a stopped rebase is done on the command line.
- Differences never use external diff or text conversion programs, because a
  repository can name any program there.

### 2026-11-30: refinements before the settings (phase 5.1)

Chosen by the human, to be implemented before phase 6. Where they differ from
earlier entries, these replace them.

- Commit: the message is written in an editor tab. After it is saved and
  closed, a dialog asks to confirm. (The human had no preference on the order;
  this is the agent's proposal, shown in the plan.)
- The git panel has one `Operations` button that opens a context menu with the
  repository actions only. A right click on a file opens a second menu with
  the file actions, including keeping one version of a conflicted file.
- Every git operation has its dialog. Fetch, push and pull still run in the
  terminal.
- Stopped operations offer Continue, Abort and Skip.
- Double click selects a word, triple click a line.
- Search and replace is a dialog that stays open and moves so as not to cover
  the match. It supports regular expressions, whole words and matches across
  lines. `enter` finds the next match and `alt+enter` adds a line to the text
  searched.
- Text fields have selection, copy, cut and paste.
- The trash has a window to restore, delete and empty, and is never cleaned
  automatically.
- HTML highlighting covers JavaScript, CSS, JSON, TypeScript and `style`
  attributes.
- A line longer than 10000 characters gives a warning and forces visual wrap,
  without changing the file. Lower the limit if drawing has problems. Only the
  visible part of long lines is laid out.
- Single line text that is too long is always cut with an ellipsis, wherever
  it is. Paths keep their end. The git panel also shows the selected item in
  the status bar, cut the same way.
- The message shown without git stays as it is.

### 2026-11-30: languages

- English is built into the program and is the fallback.
- Other languages are packs separate from the program, in `locales/` inside
  the folder of the user settings. They are installed by copying the file, or
  from the settings. Italian is the first one.
- The language follows the system, and can be forced in the settings or with
  `--lang`.
- Italian uses sentence case.
- Shortcuts with `ctrl`, function keys and other special keys are the same in
  every language. The letters that open menus (`alt` and a letter) and that
  choose menu items and dialog buttons are set by each language, from the
  translated words. This replaces the earlier choice of the same letters
  everywhere.
- Messages written by git are not translated by ApCode.
- Reason: decisions of the human.

### 2026-11-30: moving with the keyboard

- `tab` and `shift+tab` move between elements, in the git panel and in every
  other context where it is possible. Arrows move inside a list.
- In the git panel, `enter` on a file opens its menu, and the `Operations`
  button is reached with `tab`. No `o` or `.` keys are added. This replaces
  the proposal of those two keys.
- Reason: decision of the human.
- In the code editor `tab` keeps indenting, and `f6` leaves it.
- The direct keys of the git panel (`s`, `u`, `a`, `d`, `x`, `b` and `space`)
  are removed: its actions are in the menus.

## Conventions

- Repository content is in English. Conversations follow the human's
  language.
- Go code follows `gofmt`, `go vet` and Effective Go.
- Commit messages: imperative mood, summary of at most 72 characters.
- Roadmap progress is tracked only in `ROADMAP.md`.

## Open questions

- The terminal layer has been run only on Linux (pseudo-terminal). Windows
  and macOS have been checked by cross-compilation and still need a run of
  `cmd/termdemo` on real machines.
- Which agent backends to support first: HTTP providers (which ones), and
  which command-line agents for the external process backend.
- Whether to include an integrated terminal panel.
