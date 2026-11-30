# AGENTS.md

Operating rules for every AI agent working on the ApCode repository.
Read this file in full before doing anything else.

## 1. This file

- AI agents must not modify this file without prior authorization or the
  explicit consent of a human maintainer.
- If a rule here seems wrong, outdated or in conflict with a request, stop and
  ask the human (see section 4) instead of editing the file.

## 2. Project documents

| File | Purpose |
| --- | --- |
| `ROADMAP.md` | The project roadmap: phases, goals and tasks. Tasks are marked as done (`[x]`) or pending (`[ ]`) there, and nowhere else. |
| `MEMORY.md` | Decisions, conventions and open questions. Every technical or design choice must be recorded there, with its date and reason. |
| `README.md` | Public description of the project for users. |
| `LICENSE` | GNU General Public License v3.0. |

- Before starting work, read `ROADMAP.md` and `MEMORY.md`.
- When a task is completed, mark it in `ROADMAP.md` in the same commit.
- When a choice is made (by the agent or by the human), record it in
  `MEMORY.md` in the same commit. Never contradict a recorded decision without
  asking first.

## 3. Language

- Conversations with humans must be held in the language the human writes in.
- Everything inside the repository is written in English: source code,
  identifiers, file and directory names, comments, commit messages, and all
  Markdown files (`.md`), including this one.
- The only exception is the translated text inside language packs. Their file
  names and keys are still in English.

## 4. Questions and doubts

- When the agent has a doubt, it must ask the human through interactive polls
  (multiple-choice questions, with the option of a free answer), written in
  the human's language.
- Ask before acting when a choice is hard to undo, adds a dependency, changes
  a recorded decision, or is not covered by `ROADMAP.md` and `MEMORY.md`.

## 5. Code style

- Follow the official, idiomatic standard style of each language used, for
  example `gofmt` and Effective Go for Go, and the same level of rigour for
  any other language.
- Respect that style in every detail: comments (in English), indentation,
  spacing, blank lines, line breaks, and punctuation.
- Comments are full sentences with proper capitalization and punctuation.
  Every exported Go identifier has a doc comment that starts with its name.
- Files end with a single newline. No trailing whitespace.
- Code must pass `gofmt -l .` (empty output), `go vet ./...` and
  `go test ./...` before every commit.

## 6. Dependencies

- Use as few dependencies as possible. The Go standard library comes first.
- The only third-party modules allowed are the ones listed in `MEMORY.md`.
  Adding any other dependency requires explicit consent from the human.

## 7. Git workflow

- Work only on the `main` branch. Do not create other branches.
- Each roadmap phase ends with a commit. At the end of every phase, ask the
  human whether to commit only, or to commit and push.
- Commit messages are in English, in the imperative mood, with a short
  summary line (at most 72 characters), a blank line, and an optional body.
- Never rewrite published history and never force-push.

## 8. Versioning and releases

- The version stays below `1.0.0` during development. Version `1.0.0` is
  released when the roadmap is complete.
- Releases are published on GitHub Releases for Windows, Linux and macOS,
  built locally from a `v*` tag with `go run ./cmd/devtool release`.
- GitHub Actions are not used. Do not add workflows to the repository.
- Never create or push a tag without explicit consent from the human.

## 9. User interface rules

These rules are mandatory for every screen, widget, message and document
that describes the interface:

- Classic text-mode look: solid colors, box-drawing frames, simple drop
  shadows, a menu bar, and dialog windows.
- No glow effects, no gradients, no emoji, and no emoticons.
- No uppercase text: never write in all caps. In English, names and commands
  (buttons, menus, titles, field labels) use Title Case and messages use
  sentence case. In Italian, both use sentence case. Key names and status bar
  hints are lowercase in every language.
- Keep decorations and badges on text and numbers to a minimum.
- The status bar always shows the main navigation shortcuts for the current
  context.
- Do not mention or reference other products as the source of the design.
