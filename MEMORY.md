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

- Two built-in themes: `blue` (blue background) and `black` (black
  background, the default since 2026-12-07). The user switches between them from the settings and with a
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

- Replaced on 2026-12-07 by "official command line agents".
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
- Module path: `github.com/adrianptr/apcode` (lowercase).
  (Until 2026-12-03 it was `github.com/aptecstudio/apcode`. It changed with
  the links to the repository, by decision of the human, so that the module
  path names the repository where the code is: `github.com/adrianptr/ApCode`.)

### 2026-11-30: git, versioning and releases

- Work only on `main`.
- At the end of every roadmap phase the human chooses between commit only,
  and commit and push.
- The version stays below `1.0.0` until the roadmap is complete. Version
  `1.0.0` is the first public release.
- The version is injected at build time with
  `-ldflags "-X github.com/adrianptr/apcode/internal/version.Version=..."`.
  (Since 2026-12-03 it comes from the file `VERSION`; see "version 1.0.0-beta
  and the changelog".)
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
  are `<  ok  >` (without the angle brackets since 2026-12-07) with a
  highlighted letter that presses them; text fields and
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

### 2026-12-02: languages embedded in HTML

- A `script` element is highlighted from its `type` and `lang` attributes:
  JSON for `type` values that contain `json`, TypeScript for `lang` values
  `ts`, `tsx` and `typescript` or a `type` that contains `typescript`.
  JavaScript, `module` and an empty `type` stay JavaScript. Any other `type`
  (for example `text/template`) is not highlighted.
- The attribute value is read only when it ends on the same line as its
  start, quoted or not.
- A `style` attribute is highlighted as CSS declarations, also when it spans
  several lines. Other attributes stay plain strings.
- Reason: decision of the human.

### 2026-12-02: texts that are too long

- A single line text that does not fit is cut at its end and takes three
  dots (`ui.Ellipsis`). Paths are cut in the middle, keeping their start and
  their end (`ui.Middle`). This replaces the cut at the start that the git
  panel used for paths.
- It applies to list items, tree names, commit summaries, branch names, tab
  and project names, dialog and frame titles, poll titles and options, and
  check box and radio labels. Buttons and menus are not cut.
- Reason: decision of the human.

### 2026-12-02: very long lines

- A line is very long when it has more than 10,000 characters. The bytes are
  checked first, and the characters are counted only for lines of 10,000 to
  40,000 bytes. The highlighting keeps its own limit of 10,000 bytes.
- A very long line is always wrapped on the screen, even when soft wrap is
  off, and only that line: the others keep the setting. The text and the
  setting are not changed.
- The warning is a note in the status bar, `long line, wrapped`, while the
  cursor is on such a line. There is no dialog.
- Characters are laid out in chunks of 1024, so only the parts that are
  looked at are measured.
- Reason: decision of the human.

### 2026-12-02: search and replace dialog

- The dialog is centered like the others and stays open until it is closed.
  This replaces the 2026-11-30 choice that it moves so as not to cover the
  match.
- Keys stay as recorded on 2026-11-30: `enter` finds the next match (from the
  replacement field it replaces), `shift+enter` finds the previous one, and
  `alt+enter` adds a line to the field. `f3` and `shift+f3` work from
  anywhere in the dialog.
- Find and Replace are fields of three rows, so a pattern and its replacement
  can have several lines. One dialog has both fields; `ctrl+r` starts in the
  replacement.
- The text is searched as a whole. In a regular expression `^` and `$` stand
  for the start and the end of every line, `.` does not match a line break,
  and `\s` and negated classes do.
- A whole word is checked on a side only when the match starts or ends with a
  letter, a digit or an underscore. In a regular expression it is limited
  with `\b` on both sides.
- Reason: decision of the human.

### 2026-12-02: stopped operations and conflicted files

- Skip is offered for a rebase, a cherry-pick and a revert, after asking. A
  merge has nothing to skip, so it has no Skip button.
- Enter on a conflicted file, while an operation is stopped, opens a dialog
  with `Keep Mine`, `Keep Incoming`, `Edit` and `Cancel`. When the file menu
  is built, one of its items opens the same dialog.
- Mine is the work of the person who stopped the operation: the current branch
  in a merge, a cherry-pick or a revert, and the commit being applied in a
  rebase. Incoming is the other side. git swaps its own `ours` and `theirs`
  in a rebase, so ApCode chooses the side from the operation.
- Keeping a side in which the file does not exist deletes the file. The side
  is looked for in the index, because the messages of git are translated.
- The buttons of the git panel are one cell apart when they fit, and touch
  when they do not.
- Reason: decision of the human.

### 2026-12-02: git menus and the commit message

- The git panel has the `Operations` button instead of the message field and
  the Commit, Push, Pull, Continue, Abort and Skip buttons. Its menu has
  Commit, Stage All, Fetch, Push, Pull, New Branch, Refresh, Continue, Abort
  and Skip. The last three are disabled unless an operation is stopped, and
  Skip also for a merge. The Git menu of the menu bar lists the same items
  after the actions on the selected file.
- Enter or a right click on a file of the panel opens its menu: Stage or
  Unstage, Diff, Discard (only for changes that are not staged), Open, Copy
  Path and Show History. Enter on a branch or a commit works as before.
- The menu of a conflicted file, while an operation is stopped, starts with
  Keep Mine and Keep Incoming. Each one asks first, saying where the two
  versions come from, so the dialog `Resolve Conflict` of 2026-12-02 is now
  this confirmation. Enter on such a file no longer shows the diff directly.
- Copy Path copies the path from the root of the repository. Open refuses a
  file outside the project. Show History opens a read only tab with
  `git log --follow` for the file: hash, date, author and summary.
- The direct keys of the panel are removed, as decided on 2026-11-30.
- Commit opens the tab `Commit message`, for the file `COMMIT_EDITMSG` in the
  git directory. A new message starts with an empty line and comments that
  list the staged files. Closing the tab (and answering the question about
  unsaved changes) removes the comment lines. An empty message cancels the
  commit; otherwise a dialog shows the message with Commit, Edit and Cancel.
  Edit opens the tab again with the text as it was left.
- The tab of the message is not part of the drafts, and nothing is recovered
  for it. A commit needs staged changes before the tab opens.
- A menu can open anywhere with `ContextMenu` of the user interface package.
  It has no bar, so left and right do nothing, and it moves to fit the screen.
- Reason: decisions of the human.

### 2026-12-02: how the languages work

- Every text of the interface has a symbolic key in lower case, with dots and
  underscores (`git.stage_all`), asked for with `i18n.T(key, values...)`. The
  English texts are in `internal/i18n/en.json`, embedded in the program. A
  pack is a JSON file with `language` (the code), `name` (in that language)
  and `texts`. A text that a pack lacks is English, and an unknown key shows
  itself. Packs are not given other keys than the program has.
- Texts that take values use `%s`, `%d` and so on, with `%[2]s` to change the
  order. A pack text that takes other values than the English one is left out
  when the pack is read, and the installer says how many were left out.
- Short hints and the titles of commands are written in English in the code
  and translated when drawn, under the key `hint.` followed by the English
  words (`hint.find next`). This avoids a key for each of the many lists of
  keys. A hint that has no text is shown as written.
- Errors that are compared with `errors.Is` (`git.ErrNotRepository`, the
  errors of `textfile` and of the search) are `i18n.Err(key)`, which is
  translated when the message is read.
- The language is chosen with the option `--lang`, then the language in the
  settings (`language` in `config.json`, empty to follow the system), then the
  system: `LC_ALL`, `LC_MESSAGES`, `LANGUAGE` and `LANG`, and the locale of the
  user on Windows. `C` and `POSIX` mean no language. A system language with no
  pack is English. An option or a setting for a pack that is not installed is
  an error, and with the setting the program starts in English.
- Packs are in the `locales/` folder inside the settings folder, named after
  their code (`it.json`). Settings, Language lists the system language,
  English and the installed packs, and applies the choice at once, also to the
  menus and to the titles that were already drawn. Install asks for the path of
  a file, checks it, and copies it. A pack for `en` is refused.
- The repository has the Italian pack in `locales/it.json`, and the release
  archives include `locales/*.json`. A test checks that it has every text of
  the program, takes the same values, and uses sentence case.
- A test reads the source and checks that every key used has an English text,
  that no text is unused, and that every hint has its text.
- Reason: decisions of the human (symbolic keys, JSON, the Language dialog
  with Install). The hints are the agent's choice, to keep the change small.

### 2026-12-02: settings (phase 6)

- The model is in `internal/settings`; `internal/state` reads and writes the
  files. `config.json` of the user has `language`, `appearance` (`theme`,
  `project_bar`), `editor`, `git`, `keys` and `agents`. A file from before the
  sections, with `auto_save` and `soft_wrap` at the top, is still read and is
  written in the new form.
- The settings window (`f9`, and Settings in the menu bar, one entry for each
  section) has the sections on the left and their options on the right, with
  Ok, Apply and Cancel. It edits copies, and keeps them only when they are
  valid. It replaces the dialogs Editor, Language and Project Settings. The
  command `editor settings` is now `settings`. Reason: decision of the human.
- A project can change only the options of the editor (`auto_save`,
  `soft_wrap`, `indent`, `indent_width`, `tab_width`), in
  `.apcode/config.json`, together with `session_in_project`. Only the values
  that differ from the ones of the user are kept in the project, and an option
  that is not there follows the user. `alt+z` changes soft wrapping in the
  project when it sets that option, and for the user otherwise. Reason:
  decision of the human.
- Options of the editor: auto save, soft wrap, indent (`auto`, `tabs` or
  `spaces`, where `auto` is as the file or its language does), the spaces per
  level (1 to 16) and the width of a tab (1 to 16). Options of git: how often
  the repository is read (1 to 3600 seconds), the commits in the history (1 to
  1000) and what a pull does when both branches have new commits (`ask`,
  `merge` or `rebase`). Appearance: the theme, which is now kept, and whether
  the project bar shows, which is now kept too. These sets are the agent's
  choice.
- Keys are changed in the section Keybindings: Enter or Change on a command
  asks for the new key, which replaces its keys. A key that another command has
  is refused, naming that command; so are escape, enter, tab, backspace, the
  arrows and a key without `ctrl`, `alt` or a function key, because the
  widgets use them. Reset returns the usual keys of a command, and Reset All of
  all of them. `keys` in the file maps the name of a command to its keys; one
  that is not known, not valid or taken is reported and keeps its usual keys.
  Reason: decision of the human.
- An agent profile has `name`, `backend` (`http` with an `endpoint`, or
  `process` with a `command`), `model`, `credentials_env`, `system_prompt`,
  `permissions` and `limits`. The permissions are `read`, `write`, `run` and
  `network`, each `deny`, `ask` or `allow`; that is also the approval policy:
  `ask` means that the human approves each time. The limits are `max_tokens`,
  `timeout_seconds` and `max_steps`, where zero means no limit. A new profile
  reads files, asks before writing and running, and has no network. Names are
  unique, and one profile is the default. Reason: decision of the human for
  the three states; the fields are the agent's choice.
- Secrets are never kept: `credentials_env` is the name of an environment
  variable, which must look like one (letters, digits and underscores). An
  address with a user name or a `key=` in it is refused. A profile with a field
  named `api_key`, `key`, `token`, `secret`, `password`, `authorization` or
  `credentials` is reported, and the field is not read or written back.
  `settings.Secret` reads the key from the variable when an agent needs it.
- When a file is read, each value that is not valid is replaced by the usual
  one, a profile that cannot be used is dropped, and a window lists the
  problems with the path of each setting. Saving refuses settings that are not
  valid. The messages are translated, and the paths of the settings are not.

### 2026-12-02: agents and the terminal (phase 7)

Replaced on 2026-12-07 by "official command line agents". The parts about the terminal still hold.

All of these are decisions of the human, taken before the phase starts, unless
a line says that it is the agent's proposal.

- The `http` backend has two adapters behind one interface: the Messages API
  of Anthropic, with streaming and tools, and the OpenAI compatible Chat
  Completions, which also cover Ollama, LM Studio, OpenRouter and similar
  services. The endpoint of the profile chooses the service. Agent's proposal:
  the profile gets a `protocol` field (`anthropic` or `openai`) to say which
  adapter to use, because an address does not always tell. Standard library
  only.
- The `process` backend speaks the Agent Client Protocol (JSON-RPC over stdin
  and stdout), with ApCode as the client: the agent asks ApCode to read and
  write files (through the open editors), to ask for permissions, and to show
  its edits as diffs. A protocol of our own and a raw terminal for the agent
  were both refused.
- There is an integrated terminal panel, in this phase. It sits in the bottom
  row next to the agents, opens and closes with a key like the other sections,
  and can be put side by side with other panels. It needs a pseudo terminal on
  every system, with `golang.org/x/sys` (allowed) for Windows.
- Conversations are saved per agent and per project in the folder of the
  user, `os.UserConfigDir()/apcode/conversations/`, as JSON lines, and never in
  the repository. A setting can keep them in the project instead, as the
  session can. Without it, nothing of a conversation is ever in a commit.
- A change proposed by an agent opens as a read only tab of differences with
  Apply and Reject. Apply makes it an undoable change in the editor of the
  file, which is opened in a tab and saved by the user like any other change.
  When the permission to write is `allow`, the change is applied without
  asking, and its diff stays in the history of the conversation.
- A command of an agent runs in the integrated terminal, in the folder of the
  project, after a confirmation. The permission `run` of the profile can be set
  to `allow` in the settings, and then it does not ask. The agent receives the
  output, cut at a limit, and the exit code. The time limit of the profile
  applies. The environment variables named by `credentials_env` of the
  profiles are not passed to the command.
- The agents of a project are in its session: opening the project opens them
  again, with their conversation, and closing the panel of one stops it, asking
  first if it is working. At exit every agent is stopped. A new agent is made
  from a profile, with an entry of the menu and a key (agent's proposal).

### 2026-12-03: agent panels and lifecycle (phase 7, block 1)

Replaced on 2026-12-07 by "official command line agents".

Phase 7 is done in blocks. The order is: 1 panels and lifecycle, 2 integrated
terminal, 3 tools, permissions and edits, 4 HTTP backends, 5 the `process`
backend with the Agent Client Protocol, 6 history and the session. After each
block the tests, the documents and a local commit are done, and the human is
told before the next block. The push is asked at the end of the phase. The
human can be addressed with `tu`.

- `internal/agent` holds the `Agent` interface (`Send`, `Cancel`, `Stop`,
  `Events`), the events (`Text`, `Done`, `Error`, `Info`), the conversation and
  the registry of backends. A backend is started from a profile with
  `agent.New`; one that is not registered gives an error that the panel shows.
  Until blocks 4 and 5, `http` and `process` are not registered, so a panel for
  them opens stopped, with the reason. The tests register a fake one.
- Every event carries the number of its turn. Cancelling or restarting starts
  a new turn number, and the late events of the old one are left out.
- A panel has the conversation above a box of three rows. Enter sends, and
  alt+enter goes to a new line. Escape cancels the answer in progress, and
  does nothing otherwise. ctrl+w closes the agent when its box has the focus,
  asking first if it is answering. The page keys scroll the conversation, the
  arrows do it while the box is empty, and so does the wheel of the mouse. The
  panel gets these keys before the editor of the box (`Editor.Before`).
- The panels of a project are side by side in the agents section, one frame
  each, titled with the profile and the state (`ready`, `answering` or
  `stopped`). With none, the section says that `f4` starts one.
- The menu Agents (after Git) has `New Agent: <profile>` for each profile (or
  `New Agent...` which opens the settings when there are none), then Cancel
  Response, Restart and Close Agent, which act on the agent that has the
  focus, or else the last one that had it. `f4` starts an agent from the
  default profile, or the only one, or lists the profiles to choose from.
  Restart keeps the conversation.
- Closing a project stops its agents, and so does leaving the program. `f6`
  visits every panel. The agents are not yet remembered in the session.
- Reason: decisions of the human for the menu and the keys; the rest is the
  agent's choice.

### 2026-12-03: the integrated terminal (phase 7, block 2)

Decisions of the human, taken before the block starts.

- The panel is a real terminal emulator with a grid of cells: it reads the
  escape sequences (cursor, colors, erasing, scrolling, the alternate screen)
  and keeps a scrollback, so that full screen programs such as vim, less and
  htop work. A line based output was refused.
- The shell is the one of the user: `$SHELL`, or `/bin/sh`, on Linux and macOS.
  On Windows it is `cmd.exe` by default, through ConPTY, and the settings can
  name another program (PowerShell for example). ConPTY needs Windows 10
  version 1809; before it the panel says that it is not available (agent's
  assumption for the floor).
- Every key goes to the program in the terminal, except `f6` (next section),
  `f10` (the menu) and `f4` (a new agent). Closing the panel is done from the
  menu, and when the program ends (agent's proposal: the panel stays with a
  message, and enter closes it).
- Settings get a new section, Terminal: the program of the shell (empty for
  the one of the user), the lines of scrollback (5000 by default) and the
  folder to start in (the project or the home). It is global, in `config.json`.

### 2026-12-03: integrated terminal, as built (phase 7, block 2)

- `internal/vt` is the emulator: a parser of escape sequences (CSI, OSC, the
  strings that are skipped, the line drawing set), a grid of `screen.Cell`s with
  a history, the alternate screen, scroll regions, wide and combining
  characters, and the answers to the questions of programs (cursor position,
  what the terminal is). It also turns keys and pastes into bytes, with the
  arrows in their application form when the program asks. Resizing does not
  rewrap the lines. The mouse, the sequences for the shape of the cursor and
  the hyperlinks are not read.
- `internal/pty` starts a program in a pseudo terminal: `/dev/ptmx` on Linux
  and macOS (with `golang.org/x/sys/unix`), ConPTY on Windows (with
  `golang.org/x/sys/windows`), and an error elsewhere. The program leads its own
  session, closing hangs up on its group, and its environment says
  `TERM=xterm-256color` and `COLORTERM=truecolor`.
- A terminal is a panel of the bottom row, in the order it was opened with the
  agents. `f5` opens one, and View has New Terminal and Close Terminal. Its
  title is `Terminal`, then the title that the program set. Only `f6`, `f10`
  and `f4` stay with ApCode: so `alt+shift+up` and the others that resize the
  panes go to the program, and the panes are resized after leaving with `f6`.
  `shift+pgup`, `shift+pgdn` and the wheel scroll the history, and typing
  returns to the end. When the program ends the panel says so, and enter closes
  it. Closing a terminal that runs asks first; the project and the program
  stop the terminals.
- The option `scrollback` is read when a terminal opens, so a change applies to
  the terminals that open afterwards, as the settings say.
- Not run on a real Windows: ConPTY and the code for it are only compiled for
  `windows` and `windows/arm64`, and the pseudo terminal of macOS only for
  `darwin`, `darwin/arm64` and `freebsd`. The Linux tests use a real shell.
  The program was also run end to end in a pseudo terminal on Linux.

### Position of the terminals (decided 2026-12-03)

- The terminals are not in the row of the agents any more. The bottom area has
  two rows: the agents on top, side by side, and below them the terminals, side
  by side, using the whole width of the window. This replaces the decision
  "panel beside the agents" of 2026-12-02.
- A row with nothing to show is hidden: with terminals and no agents only the
  terminals are shown, and the empty-area message appears only when there is no
  panel at all. `f8` hides and shows both rows, and the session keeps the height
  of each row (`terminals_height`). `f6` visits the agents, then the terminals.
  `alt+shift+up` and `alt+shift+down` move the boundary under the editor.

### Agent tools, permissions and edits (decided 2026-12-03)

Replaced on 2026-12-07 by "official command line agents".

- Tool set: read a file, list a folder, search text, propose an edit (with a
  diff), create and delete a file, run a command, open a file in the editor,
  ask the user a multiple-choice question, and read-only git tools (status,
  diff, log) built on the existing git code. The tools live in their own
  package and are independent of the backends.
- Reach: the project folder, with paths resolved through symbolic links. A
  path outside the project is allowed only after an explicit confirmation of
  the user (or an explicit consent given in the settings). `.git` and
  `.apcode` are read only for the agents.
- Edits: a dialog shows the colored diff with Apply and Reject; nothing is
  written before Apply. A file that is open with unsaved changes is warned
  about.
- Commands: the command and its streamed output appear as a block in the
  conversation, after an approval. It runs as a process with a pseudo
  terminal and no panel; a key opens it in a real terminal. This replaces the
  earlier idea of running agent commands in the integrated terminal panel.
  The approval offers Allow Once, Allow for This Session (for the command or
  its prefix) and Deny; permanent rules stay in the three-state permissions
  of the settings. The environment variables of the agent keys are not passed
  to the commands.

### Agent tools: as built (2026-12-03)

Replaced on 2026-12-07 by "official command line agents".

- Package `internal/tools`: twelve tools (`read_file`, `list_dir`, `search`,
  `edit_file`, `write_file`, `delete_file`, `run_command`, `git_status`,
  `git_diff`, `git_log`, `open_file`, `ask_user`). A backend lists them with
  `Set.Definitions()` and runs a call with `Set.Call`. The set reaches the
  user only through a `Host`, which the application implements
  (`internal/app/agenthost.go`). A backend gets its set in `agent.Env`, so the
  signature of `agent.Factory` and `agent.New` changed.
- Permissions: `read`, `write` and `run` of the profile say deny, ask or
  allow. A tool that is denied is not offered to the model. A new permission,
  `outside`, decides what happens with a path outside the project (default
  ask), and the settings window has a row for it. Ask for `write` shows the
  diff dialog (Apply, Reject; Reject is the default); allow writes at once. In
  both cases the conversation keeps the block with the lines changed.
- Answers for the session: "Allow for This Session" holds until the agent is
  restarted. For a command it holds for its program, when the line is a simple
  command; a line with `;`, `&`, `|`, quotes, `$` and the like is its own key,
  so allowing `go` does not allow `go test; rm -rf ~`. For a path outside the
  project it holds for its folder. Read has one key for the session.
- Files: read, write and delete go through `internal/textfile`, so encodings
  and line endings are kept and writes are atomic. `.git` and `.apcode` cannot
  be written. Paths are resolved through symbolic links before the check.
  Search skips `.git` and `node_modules`, binary files and files over 2 MiB.
- Limits (fixed here): a read returns at most 2000 lines or 256 KiB, a listing
  500 entries, a search 100 matches (lines cut at 300 characters), the git
  tools 64 KiB. A command returns the last 24 KiB of its output and its exit
  code, runs two minutes unless the call asks for less or more (at most ten
  minutes), and is stopped when the time is over or the turn is cancelled.
- Commands run in a pseudo terminal with the shell of the system (`/bin/sh -c`,
  `cmd.exe /C`), in the project folder or a folder inside it. The environment
  is the one of ApCode without the variables named in `credentials_env` of the
  profiles, and with `NO_COLOR=1`, `PAGER=cat` and `GIT_PAGER=cat`. The escape
  sequences are removed from the output.
- Polls use `ui.Poll` as an overlay over the screen, with the options and a
  free answer; skipping gives the model a note.
- Not done: the key that opens a running command in a real terminal, which the
  decision of this day mentions. The output is read in the conversation. It
  needs a terminal panel that adopts a running process, and waits for a
  decision.
- Not run on a real Windows: the command tool and `cmd.exe /C` are only
  compiled for it; the tests of the commands need a Unix shell.

### HTTP backends (decided and built 2026-12-03)

Replaced on 2026-12-07 by "official command line agents".

- The profile has a `protocol` field, `anthropic` or `openai`, beside the
  backend (the window of the profile shows it when the backend is `http`).
  Without it, `openai`. The settings window also has `on_limit`, `stop` or
  `wait` (Stop, Wait and Continue).
- The address is optional: without it, the official one of the protocol
  (`https://api.anthropic.com`, `https://api.openai.com/v1`). The model is
  required for the `http` backend, and no model name is written in the code.
  The key comes from the variable named in `credentials_env`, and goes only in
  the header of the protocol (`x-api-key`, `Authorization: Bearer`). A profile
  without a variable sends none, as local servers need.
- Package `internal/llm`, standard library only: server-sent events, one
  provider for each protocol, and one loop of model and tools. It is
  registered by `cmd/apcode` with `llm.Register()`.
- Each turn sends the whole conversation, with the calls to the tools and their
  results. Above 400000 characters the oldest results of the tools are cut to
  300 characters, with a note; the messages stay. When an agent starts again,
  the user messages and the answers of the panel are its history
  (`agent.Env.History`); the tools are not.
- Limits of the profile: `max_tokens` (8192 when zero, as the Messages API
  needs one), `max_steps` (rounds of model and tools in a turn) and
  `timeout_seconds` (the whole turn). Esc cancels the request in progress.
- Errors: a failure that may pass (network, 408, 425, 429, 5xx, 529) is sent
  again up to twice, after 1 and 2 seconds, or after the `Retry-After` of the
  service when it is at most 30 seconds. Nothing is sent again once part of the
  answer was shown. A 429 whose wait is longer than 30 seconds is the usage
  limit: with `stop` the user is told when it resets; with `wait` a note says
  so, the agent waits (and goes on with the same turn), also after a 429 that
  gives no time, for five minutes. The reset time comes from `Retry-After` and
  the rate limit headers of the two protocols. Only a note is shown while it
  waits; there is no special state of the panel.
- The client does not follow redirects, so that a key does not go to another
  address, and a stream that stays silent for 90 seconds is ended.
- The `network` permission of the profile is for tools that reach the network,
  which there are none yet. The connection to the model itself does not depend
  on it.
- Not run against the real services: the tests use servers of their own that
  answer as the two protocols do. The details of the real APIs (for example
  extra fields) may need adjustments when tried with a key.

### Process backend and keys (decided 2026-12-03)

Replaced on 2026-12-07 by "official command line agents".

- The `process` backend speaks the Agent Client Protocol over the standard
  input and output of the program in `command`, which starts in the project
  folder.
- What ApCode gives to an ACP agent: reading and writing files through ApCode
  (with the diff review and the limits of the tools), commands (with the
  approvals of the tools), and the requests of permission as the dialogs Allow
  Once, Allow for This Session and Deny.
- Environment of the program: the one of ApCode without the variables named in
  `credentials_env` of the other profiles. The variable of its own profile is
  set to its key.
- When the program ends by itself it is started again, up to three times in a
  row; after that the panel says that the agent stopped, with the last lines
  that the program wrote on its error output.
- Keys: the settings still hold only the name of the variable, never the key.
  The key is looked up in this order: the environment variable, the key store
  of the system, and the memory of the session. When none has it, a window asks
  for it (the text is hidden), and it is kept in the key store when that exists,
  and else only in memory. It is never written in a file. This holds for the
  `http` and the `process` backends. The settings window can set and forget the
  key of a profile.
- The key store uses no new dependency: `security` on macOS, `secret-tool` on
  Linux when it is installed, and Credential Manager with `golang.org/x/sys` on
  Windows. On macOS the key is an argument of `security` while it is stored, so
  another program of the same user could see it for a moment.
- As built: package `internal/secrets` (the keys, with the account
  `env:<variable>`), `ui.TextField.Mask`, and the window of the key
  (`internal/app/keys.go`) that opens when an agent starts without a key. The
  settings window of the agents has Set Key and Forget Key. The key goes to the
  backend in `agent.Env.Key`. The tests use a store of their own, and the
  scripts that act as `secret-tool` in the tests are not the real command.
- Login: the agent says which methods of login it has; ApCode asks which one to
  use in a window, and runs the login that the agent asks for, opening the
  address that the agent gives in the browser when there is one, or else
  showing it to copy.
- As built (process backend): package `internal/acp`, protocol version 1, one
  JSON message on each line. ApCode tells the agent that it offers
  `fs.readTextFile`, `fs.writeTextFile` and `terminal`. The files go through
  `Set.ReadText` and `Set.WriteText` (same perimeter, `write` permission and
  diff review as the tools of the model; a file that is not there gives the
  error -32002). The terminals are `Set.StartTerminal` (pseudo terminal, the
  `run` permission and its approval); the `env` that an agent asks for in
  `terminal/create` is not used. The requests of permission of the agent show
  as the window Permission (Allow Once, Allow for This Session, Deny) and
  choose among the options of the agent by their kind; Session picks
  `allow_always`, and a cancelled turn answers what is waiting with the
  outcome `cancelled`. The tool calls of the agent are shown as blocks of the
  conversation (event kind `agent.Activity`), with the diffs and the output of
  its terminals.
- Login: when `session/new` fails with -32000, ApCode logs in with an `agent`
  method of those that the agent lists, asking which with a poll when there are
  several, and shows the addresses that the agent writes on its error output.
  The agent opens the browser by itself. The methods of the kind `terminal` are
  not supported (ApCode does not say it has `auth.terminal`), and ApCode never
  opens an address by itself. This replaces the idea of opening the address in
  the browser, which the protocol gives no way to receive.
- Restart: a program that ends is started again up to three times in a row
  (after a second); a turn that was running gets an error. A restart opens a
  new session and does not carry the conversation to the agent, because the
  protocol does it only for agents that can load a session. After three
  failures the agent ends, with the last lines of its error output. A program
  that cannot be started at all is not tried again.
- Cancel: the agent is told with `session/cancel`, and the next message waits
  until the agent ends the old turn (at most ten seconds).
- Tested with a small agent of the tests, which is the test program itself in a
  mode. Real agents are to be tried by hand. The way to start Gemini CLI, and
  the adapters for Claude and Codex, were not checked: the documents that
  were read did not give the commands.
- Tests: a small ACP agent of the tests covers the protocol. Real agents are
  tried by hand with the user.

### Conversation history (decided 2026-12-03)

Replaced on 2026-12-07 by "official command line agents".

- Each conversation is a file of JSON Lines in the folder of the user, in a
  folder for each project: `<configuration folder>/conversations/<hash of the
  path of the project>/<id>.jsonl`. The first line is a header (version, id,
  profile, creation time); each other line is a message, written when it is
  settled (an answer that is complete, a note, a tool block that ended). The
  folders and files are private to the user (0700, 0600). A conversation with
  no message leaves no file.
- Tool blocks keep their title and state, and at most the last 4 KiB of their
  text; the text of blocks that only read (`read`, `list`, `search`, `open`) is
  not kept. Messages of the user and the agent are kept whole.
- Agents of a session are reopened when the project opens: the panels show the
  conversation at once, and the program or the connection starts when the first
  message is sent (so no process starts and no key is asked for by surprise).
  The state of such a panel is "idle". An agent whose profile no longer exists
  is not reopened, and its conversation stays in the history. An `http` agent
  gets the conversation back as its history; a `process` agent starts a new
  session, as after a restart.
- The menu Agents has History: a window lists the conversations of the project
  that are not open (date, profile, first words) to open in a new panel or to
  delete. Closing a panel keeps its conversation in the history. The 50 most
  recent are kept for each project; older ones are deleted.
- As built: package `internal/history`; identifiers look like
  `<days>-<time>-<random>` and are checked before they are used as a file name,
  because a session kept in the project folder could come from a cloned
  repository. A line that was cut at the end of a file is left out when it is
  read. `state.Session` has `agents` (profile and conversation). The panel
  keeps what is settled (`agentPanel.record`), and everything when it closes;
  a tool that was still running is kept as failed. The conversation of a panel
  without messages is not referred to in the session. The History window does
  not list the open conversations.

### Coordination of the agents (decided 2026-12-03)

Replaced on 2026-12-07 by "official command line agents".

- Shared context: the file `.apcode/context.md` of the project holds notes for
  all the agents. The user edits it by hand, and the agents of the model read
  and replace it with the tools `read_notes` and `write_notes` (which follow the
  `write` permission and its review, although `.apcode` is otherwise read only
  for them). Its text, at most 20 KiB, is added to the system prompt of every
  `http` agent at each step, and sent to a `process` agent at the start of its
  session, as an extra block of its first message. It lives in the project, so
  it is shared with the team.
- Conflicts: each agent remembers the stamp of the files that it read or wrote.
  A whole-file write, a deletion or a write by an agent of the process kind is
  refused when the file on the disk changed since then (by another agent, by the
  user or by a program), and the agent is told to read it again; the stamp is
  checked again after the review, which may take a while. An `edit_file` works
  on the text that it reads at that moment, so it needs no earlier read. A file
  that the user changed in the editor and did not save is still shown in the
  review window.
- Handoff: the tool `handoff` (agent and task) asks the user in a window (who,
  to whom, what). If accepted, the task is a message of the user in the panel of
  the other agent, marked as coming from the first one, and that agent starts
  at once; if it is busy, the call fails and the agent is told. The target is a
  panel of the profile of that name, or a new one when there is none. Agents of
  the `process` kind cannot call it, because they have no tools of ApCode. The
  menu Agents has Send to Agent to do it by hand.
- Activity log: `<configuration folder>/activity/<hash of the project>.jsonl`,
  one line for each event (time, agent, kind, detail): tool calls that ended,
  files written, permissions asked and what the user answered, handoffs,
  conflicts and the start and end of agents. It holds titles and paths, never
  the content of files. The last 5000 events are kept. The window is Agents,
  Activity.
- As built: `tools.Set` has `seen` (the stamp of each file as the agent saw it),
  `Notes()` and the tools `read_notes`, `write_notes` and `handoff`; the notes
  file is refused when `.apcode` is a link. The tool `handoff` calls
  `Host.Handoff`, which the application answers with a window (Hand Over, Deny;
  Deny is the default) and a message in the other panel. `agentPanel.submit` is
  the way into a panel for a message that does not come from its box. The log is
  `internal/activity`; the window of the menu Agents is Activity.

### Hardening and release (decided 2026-12-03)

- Help: one source for the help. The window Help (menu Help, `f1`) has topics
  you can move through: first steps, projects, editor, git, agents, terminal,
  settings and shortcuts. The texts are in the language packs (English and
  Italian), and a command of `cmd/devtool` writes `docs/USER_GUIDE.md`, in
  English, from the same texts, so the two cannot differ.
- Coverage: at least 85% of the statements in the core packages (`buffer`,
  `editor`, `textfile`, `settings`, `tools`, `agent`, `llm`, `acp`, `history`,
  `secrets`, `state`, `files`); the others are not made worse.
- Performance: measured with generated projects of 50000 files and files of
  500000 lines, with the profiler, and what takes more than 100 ms for one
  action is fixed.
- As measured (2026-12-03, `go test -run '^$' -bench Large ./internal/app` and
  `-bench SearchLarge ./internal/editor`; a 4 core virtual machine): open a
  project of 50000 files 3 ms, expand all its folders 40 ms, refresh the tree
  9 ms, git status 60 ms; open a file of 500000 lines (22 MB) 76 ms, edit and
  scroll in it about 1 ms; next match of a search in it 1 ms; replace all
  (100000 lines) 70 ms. What was fixed: the stamp of a file was a SHA-256 and
  took 150 ms on a 22 MB file, so it is now two fast checksums and the length
  (`textfile.Stamp`; the drafts that an older version wrote are seen as
  changed files, which is harmless); a search found every match in the file for
  each press of the key (now it looks only after the cursor, with the fast
  searches of the library); the count of matches stops at 10000 ("Matches: more
  than 10000"); the text of the buffer is kept until it changes
  (`Buffer.Version`); and replace all, which was quadratic in the number of
  matches (11 s for 20000), replaces the region that holds them in one change
  above 256 matches. The count with a regular expression over a very large file
  still takes about a second, but it is capped, so it is only a slow count
  when there are few matches.
- As built (help): `internal/app/help.go`. The pages are `help.*.title` and
  `help.*.text` of the language packs, with the keys filled in from the current
  bindings; the last page lists every binding. `GuideMarkdown` writes the
  guide, `go run ./cmd/devtool guide` writes `docs/USER_GUIDE.md`, `devtool
  check` and the test `TestUserGuideIsUpToDate` fail when it is not up to
  date, and the release archives carry it.
- Release: version, notes, README and local builds with `devtool` are prepared,
  but no tag is created or pushed until the user has tried everything and says
  so (see AGENTS.md).
- Push: the commits of phases 8 and 9 are pushed together at the end of phase
  9.

### Screenshots (2026-12-03)

- The images of the README are captures of the program, not mockups. The test
  `TestScreenshots` (`internal/app/screenshots_test.go`) draws four scenes on a
  made up project with scripted agents, and writes each screen as an SVG:
  `APCODE_SCREENSHOTS=/tmp/shots go test -run TestScreenshots ./internal/app`,
  then `rsvg-convert -w 1366 /tmp/shots/NAME.svg -o docs/screenshots/NAME.png`
  for `main-blue`, `main-black`, `review` and `settings`. The test is skipped
  unless the variable is set; `rsvg-convert` (librsvg) and the font DejaVu Sans
  Mono are needed, and are not part of the project. The screens are 132 by 50
  cells.
- Looking at them found a label that did not fit (`Outside the project` in the
  profile window), now `Outside project`; and the review window showed the whole
  file, so it shows the changed lines with three lines of context (`Hunks`).

### 2026-12-03: layout and separators of the git panel

- The `Operations` button is on the first row of the git panel, above the
  branch, also in a low panel. It comes first when `tab` moves in the panel,
  and its menu opens below it.
- The git panel draws a thin dim line (`─`, as above the message box of an
  agent) between its blocks: the button, the branch and upstream, the
  changes, and the branches with the history. There is no line between the
  sections inside a list.
- The lines take one row each, so they are drawn only when the panel shows
  the three rows of the branch (16 rows or more).
- Reason: choices of the human. For the lines, among lines between the
  blocks, lines also between the sections, titles drawn as lines, and empty
  rows; for the button, among the top of the panel, below the branch, and on
  the row of the branch.

### 2026-12-03: version 1.0.0-beta and the changelog

- The version is `1.0.0-beta`, written in the file `VERSION` at the root of the
  repository. The package `apcode` at the root (`apcode.go`) includes the file
  with `go:embed`, because a package can only include files below its own
  folder; `internal/version` reads it when no version is set with `-X`.
- `go run ./cmd/devtool release` refuses a version that is not the one in
  `VERSION`, and puts `CHANGELOG.md` in the archives.
- The changelog is written in `internal/version/changelog.go`, the latest
  version first, in English in every language (as the messages of git). The
  About window shows it below the name, the version and the description, and
  scrolls. `go run ./cmd/devtool changelog` writes `CHANGELOG.md`; a test and
  `devtool check` report a file that is not up to date, and a test checks that
  the latest entry is the version of `VERSION`.
- The first entry is a single `1.0.0-beta` entry that sums up what the program
  has: no earlier version was published. The local `1.0.0-rc.1` archives were
  never published, and the beta comes before it in the order of versions.
- From now on, before every push, the human is asked whether to raise the
  version; a new version changes `VERSION` and adds its changelog entry in the
  same commit.
- `CHANGELOG.md` stays in the repository and changes only with a new version:
  there is no section for changes not yet released. When the version is
  raised, its entry lists everything that changed since the previous one.
- The tag `v1.0.0-beta` and the GitHub release are made only with the explicit
  consent of the human, as every tag.
- Reason: choices of the human, among the version in the code, a file
  `VERSION`, or only the tag; a generated or hand written changelog, or one
  only in the program; the changelog inside About or behind a button; one entry
  or one for each phase, or translated entries.

### 2026-12-07: official command line agents

Decisions of the human, unless a line says otherwise.

- ApCode has no agent runtime of its own. An agent is the official command line
  program of its maker, in a panel with the terminal emulator: Claude Code,
  Codex, Gemini CLI, GitHub Copilot CLI and OpenCode, detected on the system,
  plus commands added in the settings (name and command). Login, permissions,
  review of changes and history belong to the programs. The HTTP and ACP
  backends, profiles, keys, tools, history and activity log were removed.
- Agents talk through an MCP server inside ApCode (`apcode mcp`), chosen over a
  command `apcode send` and over message files. Tools: `list_agents`,
  `send_message`, `read_notes`, `write_notes`.
- A message is typed in the terminal of the receiver, followed by enter, only
  when it signalled the end of its turn; a program that cannot signal it gets a
  confirmation first. Reason: that enter could approve a request of permission.
- Opening a project starts again the agents that were open, which resume their
  conversation where the program can.
- Agent's choices, not yet confirmed by the human: the confirmation is also
  asked when the user typed in the prompt since the turn ended, and after ten
  messages in a row without the user typing there; the window opens only after
  two seconds without typing, and enter alone puts the message off;
  `list_agents`, `send_message` and `read_notes` are allowed in advance in
  Claude Code, Codex and Copilot CLI; only the first agent of each program
  resumes, because a program resumes the last conversation of the folder.

### 2026-12-07: official command line agents, as built

- Packages: `internal/cli` (how each program starts), `internal/mcp` (the
  server), `internal/bridge` (a Unix socket in a private temporary folder),
  `internal/notes`. Each agent has a random token. `apcode hook` is what the
  programs run to signal `done` or `busy`; it always succeeds.
- Everything is given for one run. Claude Code: `--mcp-config`, `--settings`
  with the hooks, `--allowedTools`, `--continue`. Codex: `-c` overrides, with
  `notify` (which replaces the one of the user for the run), `resume --last`.
  Gemini CLI: `GEMINI_CLI_SYSTEM_SETTINGS_PATH`, not used when the system has
  settings of its own, `--resume latest`. Copilot CLI:
  `--additional-mcp-config`, `--allow-tool`, `--continue`. OpenCode:
  `OPENCODE_CONFIG_CONTENT` (the form depends on its version), `--continue` for
  versions before 2.
- A resumed program that fails within 15 seconds is started again without
  resuming.
- None of this was tried with the real programs, which were not installed: it
  follows their documentation, in part third-party pages (Copilot CLI and
  OpenCode). The exchange was run end to end with stand-in programs.
- Google replaced Gemini CLI with Antigravity CLI for consumer accounts in June
  2026. The human chose Gemini CLI.

### 2026-12-07: buttons and default theme

- Buttons have no angle brackets: a background, another one when focused, and
  the letter that presses them in its own color.
- Colors, left by the human to the agent: black (`blue` theme) or dark gray
  (`black` theme) with white text and a yellow letter; cyan with black text and
  a red letter when focused.
- The default theme is `black`, with its colors unchanged: menus and dialogs
  stay light gray. A user whose settings name `blue` keeps it.

## Conventions

- Repository content is in English. Conversations follow the human's
  language.
- Go code follows `gofmt`, `go vet` and Effective Go.
- Commit messages: imperative mood, summary of at most 72 characters.
- Roadmap progress is tracked only in `ROADMAP.md`.

## Open questions

- The terminal layer has been run only on Linux (pseudo-terminal). Windows
  and macOS have been checked by cross-compilation and still need a run of
  `cmd/termdemo` on real machines. The same holds for the pseudo terminal of
  the integrated terminal.
- How each command line agent behaves for real with what ApCode gives it, and
  with the terminal emulator (mouse, shape of the cursor and links are not
  read).
- On Windows, programs installed as `.cmd` files may not take the arguments as
  they are given.
