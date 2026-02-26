# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Overview

**miniterminal** is an all-in-one Go web terminal emulator. It spawns a real PTY shell process and exposes it over WebSocket. A bundled xterm.js web frontend connects to the WebSocket for interactive terminal access. Future channels (e.g. Telegram bot) will be added as additional consumers of the same PTY layer.

The default shell is the user's `$SHELL` (falls back to `/bin/sh`).

## Architecture

```
┌─────────────────────────────────────┐
│           Go Binary (main)          │
│                                     │
│  ┌───────────┐    ┌──────────────┐  │
│  │  pty/      │◄───│  transport/  │  │
│  │  Shell PTY │    │  WebSocket   │  │
│  │  manager   │    │  handler     │  │
│  └───────────┘    └──────┬───────┘  │
│                          │          │
│  ┌───────────────────────┘          │
│  │  web/                            │
│  │  Embedded static files           │
│  │  (xterm.js frontend)            │
│  └──────────────────────────────────┘
└─────────────────────────────────────┘
```

- **`pty/`** — Core PTY management. Spawns shell, handles read/write to the PTY file descriptor, manages resize (SIGWINCH).
- **`transport/`** — Channel adapters. WebSocket handler is the first transport. Each transport bridges a channel to the PTY layer.
- **`web/`** — Embedded static frontend (xterm.js + HTML). Served by the Go binary via `embed`.
- **`main.go`** — Wires everything together, starts HTTP server.

## Build & Run

```bash
# Initialize module (first time)
go mod init github.com/user/miniterminal

# Build
go build -o miniterminal .

# Run (starts HTTP server, default port 8080)
./miniterminal

# Run directly without building
go run .

# Run with custom port
./miniterminal -port 3000
```

## Test

```bash
# Run all tests
go test ./...

# Run tests for a specific package
go test ./pty/

# Run a single test
go test ./pty/ -run TestSpawnShell

# Verbose
go test -v ./...
```

## Key Design Decisions

- PTY is managed via `github.com/creack/pty` (standard Go PTY library).
- Web assets are embedded into the binary using Go's `embed` package — no external file dependencies at runtime.
- WebSocket uses `github.com/gorilla/websocket`.
- The PTY layer is decoupled from transports so new channels (Telegram, CLI relay, etc.) can be added without modifying the core.
- Each WebSocket connection gets its own PTY session (isolated shell per client).

## Adding a New Transport (Channel)

1. Create a new file in `transport/` (e.g. `transport/telegram.go`).
2. Implement the bridge: read from channel → write to PTY stdin; read from PTY stdout → send to channel.
3. Register the transport in `main.go`.
