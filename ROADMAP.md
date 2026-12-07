# Roadmap

ApCode is a multi-agent IDE with a text user interface. It runs inside any
terminal emulator or native console on Windows, Linux and macOS.

Legend: `[x]` done, `[ ]` pending. Each phase ends with a commit, and the
human is asked whether to commit only, or to commit and push. Version `1.0.0`
is released when every phase is complete.

## Phase 0: project bootstrap

- [x] Create `AGENTS.md`, `ROADMAP.md`, `MEMORY.md` and `README.md`.
- [x] Add the GPL-3.0 license.
- [x] Initialize the Go module with no third-party dependencies.
- [x] Add the entry point `cmd/apcode` with `--version` and `--help`.
- [x] Add `.gitignore`, `.gitattributes` and `.editorconfig`.
- [x] Add a local check command (format, vet, test, vet for every system).
- [x] Add a local release command (cross-compiled archives and checksums).
- [x] Add the first version of the icon in `docs/logo`.
- [x] Add the interface mockups to `README.md` as screenshots.

## Phase 1: terminal core

- [x] Raw mode and restore on exit, panic and signals.
- [x] Alternate screen, cursor control and synchronized output.
- [x] Virtual terminal processing and UTF-8 code page on the Windows console.
- [x] Input decoder: keys, modifiers, escape sequences, bracketed paste.
- [x] Mouse input: click, drag, wheel.
- [x] Resize detection on every platform.
- [x] Cell buffer with double buffering and minimal diff rendering.
- [x] Color support detection: 16 colors, 256 colors, true color.
- [x] Unicode width handling (wide characters, combining marks).
- [x] Unit tests for the decoder and the renderer.

## Phase 2: user interface framework

- [x] Widget model: draw, layout, focus, event routing.
- [x] Layout containers: horizontal and vertical splits, resizable panes.
- [x] Frames with box-drawing borders, titles and simple drop shadows.
- [x] Menu bar with keyboard accelerators and drop-down menus.
- [x] Modal dialog windows.
- [x] Basic widgets: label, button, check box, radio group, text field,
      list, scroll bar, tab strip.
- [x] Poll widget: single choice, multiple choice and free answer.
- [x] Status bar with context-sensitive shortcut hints.
- [x] Theme model based on color roles.
- [x] Built-in `blue` and `black` themes, switchable at runtime.
- [x] Keybinding registry shared by menus, status bar and help.

## Phase 3: workspace

- [x] Main screen layout: project bar, file tree, editor area, git panel,
      agent area, status bar.
- [x] Project bar: open, switch and close multiple projects.
- [x] File tree sidebar: lazy loading, expand and collapse.
- [x] Tree drawing: box-drawing guides, folder markers, git status per entry.
- [x] File operations: new, rename, delete, move, with confirmation.
- [x] External change detection.
- [x] Show, hide and resize every section of the screen.
- [x] Session restore per project.

## Phase 4: code editor

- [x] Text buffer based on a piece table.
- [x] Multiple tabs per project.
- [x] Cursor movement, selection, clipboard (internal and OSC 52).
- [x] Undo and redo.
- [x] Find and replace, go to line.
- [x] Line numbers, current line, soft wrap toggle.
- [x] Syntax highlighting with small built-in tokenizers.
- [x] Line endings, encodings and tab settings detection.
- [x] Large file handling.

## Phase 5: git panel

- [x] Git backend through the installed `git` executable, with machine-readable
      output (`status --porcelain=v2`, `log`, `branch`).
- [x] Clear message when git is missing or the project is not a repository.
- [x] Git panel on the right, closable and resizable, one per project.
- [x] Current branch, upstream, commits to push and to pull.
- [x] Staged changes, unstaged changes and untracked files.
- [x] Stage, unstage and discard, per file, with confirmation for discard.
- [x] Diff of a file in the editor area.
- [x] Commit message field, commit, push and pull.
- [x] Branch list: switch and create.
- [x] Commit history with hash and summary.
- [x] Automatic refresh on file changes and on focus.

## Phase 5.1: refinements

- [x] Languages: built-in English, language packs installed in `locales/`,
      system language detection, `--lang`, language settings and installation
      of a pack from them.
- [x] Italian language pack.
- [x] Git operations in dialogs, with an operations menu in the git panel and a
      context menu on files.
- [x] Commit message written in an editor tab, then confirmed in a dialog.
- [x] Continue, abort and skip a stopped operation, and keep one version of a
      conflicted file.
- [x] Cut every single line text that is too long with an ellipsis.
- [x] Test the behavior without git.
- [x] Select words and lines with two and three clicks.
- [x] Search and replace dialog: regular expressions, whole words and matches
      across lines.
- [x] Selection and clipboard in text fields.
- [x] Trash window: restore, delete and empty.
- [x] Highlight scripts, styles, JSON, TypeScript and `style` attributes inside
      HTML.
- [x] Very long lines: warning, forced visual wrap and fast drawing.

## Phase 6: settings

- [x] Configuration model in JSON: global and per project.
- [x] Settings screen with sections: general, editor, appearance,
      keybindings, git, agents.
- [x] Agent profiles: name, backend, model, endpoint, credentials source,
      system prompt, permissions, approval policy, limits.
- [x] Validation and clear error messages.
- [x] Secrets read from environment variables, never written in plain text.

## Phase 7: agent runtime

- [x] Agent interface and lifecycle: start, stop, cancel, restart.
- [x] HTTP backends with streaming (standard library only): the Anthropic
      Messages API and the OpenAI compatible Chat Completions.
- [x] External process backend for command-line agents, with the Agent Client
      Protocol.
- [x] Integrated terminal panel, with a pseudo terminal on every system.
- [x] Tool set: read file, list directory, search, propose edit, write file,
      run command, open file in the editor, ask a poll.
- [x] Permission checks and approval prompts for writes and commands.
- [x] Diff preview before applying edits.
- [x] Agent panels side by side, from one to many, each closable.
- [x] Polls from agents rendered as interactive dialogs.
- [x] Conversation history per agent and per project, kept in the folder of
      the user.
- [x] Agents of a project reopened from its session.

## Phase 8: multi-agent coordination

- [x] Shared project context for all agents.
- [x] File conflict detection between agents and the human.
- [x] Task handoff between agents.
- [x] Activity log per project.

## Phase 9: hardening and release

- [x] Test coverage on core packages.
- [x] Performance profiling on large projects.
- [x] Help screen and user documentation.
- [ ] Release `1.0.0` on GitHub Releases.

## Phase 10: official command line agents

Replaces the agent runtime of phases 7 and 8.

- [x] Agents run their official command line programs in the integrated
      terminal: Claude Code, Codex, Gemini CLI, Copilot CLI, OpenCode and
      commands of the user.
- [x] Remove the HTTP and process backends, agent profiles, keys, tools,
      conversation history and activity log of ApCode.
- [x] MCP server that lets the agents of a project talk and share notes.
- [x] Delivery of messages after the end of a turn, or after a confirmation.
- [x] Agents of a project started again, resuming their conversation.
- [x] Buttons with a background, without angle brackets.
- [x] Black theme by default.
- [ ] Try each command line agent for real.
