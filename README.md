# ApCode

ApCode is a multi-agent IDE with a text user interface. It runs inside any
terminal emulator or native console on Windows, Linux and macOS.

The project is in early development. See `ROADMAP.md` for the plan.

## Features (planned)

- Multiple projects open at the same time, in a project bar.
- Folder tree sidebar.
- Code editor with multiple tabs.
- One or more AI agents working side by side, each in its own panel.
- Agents can ask questions through interactive polls.
- A settings screen to configure the editor and every agent.
- Every section of the screen can be hidden.
- A single binary with almost no dependencies.

## Build

Requires Go (see `go.mod` for the minimum version).

```sh
go build -o apcode ./cmd/apcode
./apcode --version
```

## Releases

Prebuilt binaries for Windows, Linux and macOS are published on
[GitHub Releases](https://github.com/aptecstudio/ApCode/releases).

## License

Copyright (C) 2026 Adriano Calogero Patrizio.

ApCode is free software, released under the GNU General Public License v3.0.
See `LICENSE` for details.
