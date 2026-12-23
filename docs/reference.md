# Wisper Technical Reference

This document holds the full configuration schema, CLI flags, REST API reference, cross-platform build instructions, and architecture overview for [Wisper](https://github.com/go-gost/wisper). For the user-facing overview and quick start, see [README.md](../README.md) ([简体中文](../README_ZH.md)).

## CLI Flags & Environment Variables

Precedence for runtime overrides is **flag > environment variable > config file**. Per-run overrides never overwrite `wisper.yaml`.

| Flag | Environment Variable | Default | Description |
| --- | --- | --- | --- |
| `-addr` | — | `:8900` | HTTP API and web UI listen address |
| `-log.output` | `WISPER_LOG_OUTPUT` | Config file (`stderr` in Docker) | Log destination: `stderr`, `stdout`, `none`, or a file path |
| `-log.level` | `WISPER_LOG_LEVEL` | Config file (`info`) | Log level: `trace`, `debug`, `info`, `warn`, `error`, `fatal` |
| `-web-dir` | `WISPER_WEB_DIR` | Embedded assets | Serve built web assets from disk (development) |
| `-debug.pprof` | `WISPER_DEBUG_PPROF` | `false` | Expose `/debug/pprof/` profiling endpoints on the API address (keep off in production) |
| `-version` | — | `false` | Print version and exit |

Examples:

```bash
wisper -addr :9000
wisper -log.output stderr -log.level debug
WISPER_LOG_LEVEL=debug wisper
```

## Configuration

- **Config file**: `~/.config/wisper/wisper.yaml` (YAML, atomic writes with `wisper.yaml.bak` automatic recovery)
- **Log file**: `~/.config/wisper/logs/wisper.log` (JSON format, 10 MB rotation, 7-day retention, 10 backups)
- **Server settings**: listen address, GOST relay server (`wisper.gost.run`), public entrypoint domain (`gost.run`), TLS verification
- **Tunnel state**: persisted tunnel/entrypoint objects, stats baselines, and recent event histories (auto-restored on startup)
- **App settings**: language (`en` / `zh`), theme (`light` / `dark`), stats polling interval, Inspector URL

### P2P Settings

Private P2P tunnels, P2P entrypoints, TUN hubs, and TUN/TUN-Go entrypoints share one deployment-level P2P host. Configure it in **Settings → P2P** or in `wisper.yaml`:

```yaml
settings:
  p2p:
    derp: wss://relay.example.com/derp  # DERP relay URL (required for p2p)
    secure: true                        # Verify the relay's TLS certificate (default: true)
    caFile: /path/to/ca.pem             # Trust a self-signed relay CA
    stun: relay.example.com:3478        # STUN for IPv4 direct path (default: derived from relay host)
    direct: true                        # Try hole-punched direct path first, fall back to relay (default: true)
    ipv6: false                         # Enable IPv6 direct-path probing and candidates (default: false)
    transport: kcp                      # Data plane: "kcp" (default) or "quic"
    quic:                               # Optional QUIC tuning (ignored when transport is kcp)
      mtu: 0
      relay_batch_bytes: 0
      relay_flush: ""
      keep_alive: ""
      idle: ""
      handshake_timeout: ""
    timeouts:
      smux:                             # Optional KCP smux keepalive (defaults: 3s / 15s)
        interval: ""
        timeout: ""
```

The P2P host's base64 public key (shown on the P2P settings page) is this instance's identity. A single peer key can belong to either one P2P tunnel or one TUN hub at a time.

### Inspector

Traffic inspection is served by an external [GOST Inspector](https://github.com/go-gost/inspector) instance. Set `inspector_url` in **Settings → Inspector** (for example `http://inspector:8000`); a **Traffic Inspection** entry then appears on tunnel detail pages. Leave empty to disable.

## REST API

All routes are served under `/api/`:

| Method | Route | Description |
| --- | --- | --- |
| `GET` | `/api/tunnels` | List all tunnels |
| `POST` | `/api/tunnels` | Create a tunnel |
| `GET` | `/api/tunnels/{id}` | Get one tunnel |
| `PUT` | `/api/tunnels/{id}` | Update a tunnel (replaces and restarts) |
| `DELETE` | `/api/tunnels/{id}` | Delete a tunnel |
| `POST` | `/api/tunnels/{id}/start` | Start a stopped tunnel |
| `POST` | `/api/tunnels/{id}/stop` | Stop a running tunnel |
| `PUT` | `/api/tunnels/{id}/peers` | Update a P2P/TUN tunnel's peer allowlist, aliases, disabled list, or peer IPs |
| `POST` | `/api/tunnels/{id}/stats/reset` | Reset a tunnel's stats baseline |
| `GET` | `/api/entrypoints` | List all entrypoints |
| `POST` | `/api/entrypoints` | Create an entrypoint |
| `GET` | `/api/entrypoints/{id}` | Get one entrypoint |
| `PUT` | `/api/entrypoints/{id}` | Update an entrypoint |
| `DELETE` | `/api/entrypoints/{id}` | Delete an entrypoint |
| `POST` | `/api/entrypoints/{id}/start` | Start a stopped entrypoint |
| `POST` | `/api/entrypoints/{id}/stop` | Stop a running entrypoint |
| `POST` | `/api/entrypoints/{id}/stats/reset` | Reset an entrypoint's stats baseline |
| `GET` | `/api/entrypoints/{id}/peers` | List members/peers visible to a TUN entrypoint |
| `PUT` | `/api/entrypoints/{id}/peers` | Update a TUN entrypoint's local blocked peers |
| `GET` | `/api/entrypoints/{id}/requests` | List recent requests handled by a TUN-Go entrypoint |
| `PUT` | `/api/entrypoints/{id}/rules` | Live-update the active rule group of a TUN-Go entrypoint in place |
| `PUT` | `/api/entrypoints/{id}/rule-groups/active` | Live-switch a TUN-Go entrypoint to another rule group |
| `GET` | `/api/stats` | Aggregated stats for all tunnels and entrypoints |
| `GET` | `/api/config` | Get application settings |
| `PUT` | `/api/config` | Update application settings |
| `GET` | `/api/version` | Version and commit info |
| `GET` | `/api/events` | Host-level event history |
| `DELETE` | `/api/events` | Clear host-level event history |
| `GET` | `/api/logs` | Read recent log lines |
| `PUT` | `/api/log/level` | Change the running process's log level (non-persistent) |
| `GET` | `/api/p2p` | This host's P2P identity (public key, status) |
| `POST` | `/api/p2p/reset` | Rotate the P2P identity (requires `{"confirm":true}` and restarts P2P consumers) |
| `POST` | `/api/p2p/test` | Probe the configured DERP relay |
| `POST` | `/api/p2p/test-stun` | Probe the STUN server |
| `GET` | `/api/p2p/pending` | List peers that knocked but are not allowlisted |
| `DELETE` | `/api/p2p/pending/{key}` | Dismiss a pending peer |
| `GET` | `/api/p2p/doctor` | Plain-text P2P diagnostic report (`?peer=` narrows to one peer) |

### Request Correlation: `Wisper-Id`

A client may send a short opaque ID on any request:

```http
Wisper-Id: 3f9a1c2b
```

The backend logs it on the mutation line (`id=…`, at debug level) and the P2P seam logs it (`action=…`) on the calls that action started—the host's `Listen`, and each peer's `Warm`/`Punch`—so a UI click can be joined with the P2P work it initiated. The web UI sends a fresh ID on every request.

An absent header gets a generated 8-hex-character ID, so `curl`, the CLI, or an older bundle remains correlatable. The value is a **label only**: it is never authentication, never parsed, and never changes behavior. Background P2P logs (punch rounds, session death, keepalive) stay action-free because a single session outlives individual requests.

## Build

### Prerequisites

- Go 1.26+
- Node.js 22+
- Python 3 + Pillow (for regenerating icons via `make icons`)
- Docker (for Android APK and cross-compiled desktop installers)

### Cross-Platform Go Binaries

```bash
make all        # Linux amd64, macOS arm64 + amd64, Windows amd64 → dist/
```

### Web UI & Tests

```bash
make web        # Conditional rebuild (stamp-based; skips if no changes)
make web-force  # Force rebuild
make typecheck  # Type-check TypeScript (tsc --noEmit)
make ui-test    # Playwright UI E2E against a real wisper binary
```

### Desktop App (Tauri 2)

```bash
make linux-installer    # Linux .deb + .AppImage (Docker build)
make windows-installer  # Windows NSIS .exe installer (Docker cross-compile)
make macos-installer    # macOS ad-hoc signed .dmg (run on macOS)
make tauri-dev          # Development mode (hot-reload frontend + sidecar)
```

### Android APK

```bash
make android          # Debug APK via multi-stage Docker build → dist/android/app-debug.apk
make android-image    # Build the Android toolchain image locally if the registry is unreachable
make android-release  # Signed release APK (requires android/release.keystore + keystore.properties)
```

On Android, a revoked VPN—whether replaced by another app or disconnected by the user or system—stops the TUN entrypoint that held the device rather than racing to reclaim it. Starting the entrypoint again is one tap and preempts any competing VPN.

### Chrome Extension

```bash
make extension-zip    # Packages extension/ into Wisper_<version>_chrome.zip
```

## Architecture

```text
┌─────────────────────────────────────────────┐
│                  Browser                    │
│         (Lit web UI on localhost)           │
└──────────────────┬──────────────────────────┘
                   │ HTTP /api/*
┌──────────────────▼──────────────────────────┐
│              Go HTTP Server                 │
│  ┌─────────┐  ┌──────────┐  ┌─────────────┐ │
│  │  API    │  │  Runner  │  │  Web (SPA)  │ │
│  │ handlers│  │ (stats)  │  │ //go:embed  │ │
│  └────┬────┘  └──────────┘  └─────────────┘ │
│       │                                     │
│  ┌────▼───────────────────────────────────┐ │
│  │            Tunnel Manager              │ │
│  │ File │ HTTP │ TCP │ UDP │ P2P │ TUN    │ │
│  │ Entrypoints: TCP│UDP│P2P│TUN│TUN-Go    │ │
│  └────┬───────────────────────────────────┘ │
└───────┼─────────────────────────────────────┘
        │ WSS / GOST relay & DERP / Direct P2P
┌───────▼──────────┐
│   GOST Network   │
│ (wisper.gost.run)│
└──────────────────┘
```

Wisper is a **single Go module** (`github.com/go-gost/wisper`). The Lit web app (`web-src/`) compiles to `web/` via Vite and is embedded into the Go binary via `//go:embed`.

### Go Package Layout

| Package | Purpose |
| --- | --- |
| `main` | Entry point, flag parsing, server lifecycle |
| `web.go` | Embeds web build, serves SPA |
| `config/` | Settings, tunnel persistence (atomic + `.bak` recovery), and logging |
| `tunnel/` | Tunnel interface + 6 tunnel types (File, HTTP, TCP, UDP, P2P, TUN Hub) + LAN sharing & chain builder |
| `tunnel/entrypoint/` | 5 entrypoint types (TCP, UDP, P2P, TUN, TUN-Go) + direct mesh & split rules |
| `event/` | Bounded per-object and host event history, persisted with the config |
| `api/` | REST handlers (Go 1.22+ `ServeMux` with method routing) |
| `runner/` | Background task scheduler with cancel-by-ID |
| `runner/task/` | Stats polling, diffing, and hub liveness tasks |
| `version/` | Version and commit strings (set via `ldflags`) |

### Web App Stack

- **Lit** — Web Components with reactive state
- **@lit-labs/router** — SPA routing with lazy-loaded pages
- **Vite** — Build tool with dev proxy to the Go backend
- **CSS custom properties** — Light/dark theme system
- **Module-level stores** — Subscribe/notify pattern, zero dependencies
