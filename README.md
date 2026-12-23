# 🪄 Wisper

**Silent in · Silent out.**

English | [简体中文](README_ZH.md)

Wisper is a lightweight, self-hosted tunnel and private networking manager built on the [GOST](https://github.com/go-gost/gost) network. With a clean browser UI and native apps across desktop, mobile, and Chrome, Wisper lets you expose local services to the public internet without touching firewall rules—or build private, public-key-authenticated P2P tunnels and virtual networks—while keeping real-time traffic visibility and diagnostics right at your fingertips.

<p align="center">
  <a href="https://chromewebstore.google.com/detail/wisper-tunnel/ahlnngkgaoapogmejamomgjelgiekpgf">
    <img src="./chrome.png" alt="Available in the Chrome Web Store" width="206">
  </a>
</p>

![Wisper Demo](./wisper.gif)

*Browser-based tunnel console: create, start, stop, and monitor public tunnels, private P2P links, and virtual networks in one place.*

## Core Highlights

### 1. Public Exposure & Private P2P in One Place
Whether you want to share a local demo link in seconds or connect private machines with zero public exposure, Wisper covers both workflows from the same interface:
- **Instant Public Tunnels**: Share a local folder (File, with optional upload and Basic Auth), web app (HTTP, with custom hostname and Host-header rewrite), or raw TCP/UDP port through the GOST network—no router port forwarding required.
- **Zero-URL Private P2P**: Reach services strictly by **public key** over a DERP relay and STUN NAT traversal. Wisper automatically punches direct P2P paths (IPv4/IPv6, KCP or QUIC) and falls back to the relay seamlessly.
- **Allowlist-First Access Control**: Every P2P tunnel enforces its own inbound peer allowlist with friendly aliases, one-click enable/disable toggles, and a **Pending Peers** queue to approve or dismiss knocking peers.

### 2. Built-In Virtual Networking & Split Tunneling
Go beyond single-port forwarding with native Layer-3 networking powered by Wisper's TUN engine:
- **Self-Hosted TUN Hub**: Turn any host into a private virtual network hub over P2P—no public IP or open port needed—complete with per-peer IP assignment, optional direct mesh links between peers, and **LAN subnet sharing** (auto-selecting kernel NAT or falling back to userspace TCP/UDP).
- **Rule-Based Split Tunneling (TUN-Go)**: Route only matching destinations through the tunnel while sending everything else directly over your local network. Keep multiple named rule groups and **switch the active group live** without tearing down the VPN device, paired with a live **Recent Requests** view.

### 3. Observability & Diagnostics Inherited from GOST
Built directly on **[GOST](https://github.com/go-gost/gost)**, Wisper brings resilient connection handling together with practical, built-in troubleshooting:
- **Real-Time Traffic & Event History**: Track live bytes in/out per second, connection counts, and resettable stats baselines, alongside per-tunnel and host-wide event timelines that survive restarts.
- **Built-In P2P Doctor & Live Logs**: Probe your DERP relay and STUN mapping directly from Settings, generate plain-text P2P diagnostic reports (`Doctor`), and inspect live logs with runtime log-level switching.
- **HTTP & WebSocket Inspection**: Connect an external [GOST Inspector](https://github.com/go-gost/inspector) instance in Settings to unlock per-tunnel HTTP/WebSocket traffic inspection.

### 4. Runs Everywhere You Work
- **Single Binary (~15 MB)**: Go backend with an embedded Lit web UI (auto dark/light theme, English & Chinese), persisting state cleanly and auto-resuming tunnels on restart.
- **Native Desktop & Mobile**: Tauri 2 desktop installers for Linux (`.deb` / `.AppImage`), macOS (`.dmg`), and Windows (`.exe`), plus a native **Android APK** with `VpnService` TUN support.
- **Zero-Install Chrome Extension**: Share a local HTTP service in one click from your browser with the [Wisper Tunnel Chrome Extension](https://chromewebstore.google.com/detail/wisper-tunnel/ahlnngkgaoapogmejamomgjelgiekpgf).

## Quick Start (1 Minute)

Wisper needs no external database and creates its default configuration automatically on first launch.

### Option 1: Desktop App, Android, or Chrome Extension

- **Desktop & Android**: Download the installer for Linux (`.deb` / `.AppImage`), macOS (`.dmg`), Windows (`.exe`), or Android (`.apk`) from [GitHub Releases](https://github.com/go-gost/wisper/releases).
- **Chrome Extension**: Install directly from the [Chrome Web Store](https://chromewebstore.google.com/detail/wisper-tunnel/ahlnngkgaoapogmejamomgjelgiekpgf) for one-click local HTTP sharing.

### Option 2: Docker (Recommended for Servers)

```bash
docker run -d --name wisper \
  -p 8900:8900 \
  -v ~/.config/wisper:/root/.config/wisper \
  gogost/wisper:latest
```

Logs stream to `stderr` by default in Docker, so `docker logs -f wisper` works out of the box.

### Option 3: Prebuilt Binary

1. Download the archive for your platform from [GitHub Releases](https://github.com/go-gost/wisper/releases) and extract it.
2. Start Wisper and open **`http://localhost:8900`** in your browser:

```bash
./wisper
```

To use a custom listen address:

```bash
./wisper -addr :9000
```

## What You Can Create

### Tunnels (Expose Local → Public or Peers)

| Type | What It Does | How It's Reached |
| --- | --- | --- |
| **File** | Share a local directory over HTTPS (optional upload & auth) | `https://<hash>.gost.run` |
| **HTTP** | Expose a local HTTP service over HTTPS | `https://<hash>.gost.run` |
| **TCP** | Relay raw TCP traffic | `tcp://<hash>.gost.run:<port>` |
| **UDP** | Relay raw UDP traffic | `udp://<hash>.gost.run:<port>` |
| **P2P** | Share a local service privately with allowlisted peers | Dialed by public key over DERP/direct P2P (no public URL) |
| **TUN** | Host a private virtual network hub (with optional LAN sharing) | Peers join by public key over P2P (requires admin/root rights) |

### Entrypoints (Pull Remote → Local)

| Type | What It Does |
| --- | --- |
| **TCP** | Listen on a local TCP port and forward into a GOST tunnel |
| **UDP** | Listen on a local UDP port and forward into a GOST tunnel (with keepalive & TTL) |
| **P2P** | Forward a local TCP or UDP port to a remote peer by public key |
| **TUN** | Join a peer's virtual network via a local TUN device (supports direct mesh & peer blocking) |
| **TUN-Go** | Rule-based split-tunnel VPN—only listed destinations ride the tunnel; edits apply live |

## Everyday Configuration & Tips

- **Config & Logs**: Stored automatically under `~/.config/wisper/wisper.yaml` (with automatic `.bak` backup recovery) and `~/.config/wisper/logs/wisper.log` (JSON, 10 MB rotation, 7-day retention).
- **Setting Up P2P**: Open **Settings → P2P** to configure your DERP relay URL and copy this device's public key. All P2P tunnels, entrypoints, and TUN hubs share one host identity.
- **TUN Privileges**: Creating a TUN device on Linux/macOS requires `root` or `CAP_NET_ADMIN`, and Administrator rights on Windows; on Android, Wisper uses the built-in `VpnService`.
- **Per-Run Log Overrides**: Pass `-log.output stderr -log.level debug` (or set `WISPER_LOG_OUTPUT` / `WISPER_LOG_LEVEL`) for temporary debugging without modifying `wisper.yaml`.

## Advanced Docs & Building from Source

- **Full Technical & API Reference** (YAML schema, P2P/QUIC tuning, REST API, `Wisper-Id` tracing, cross-platform builds, and architecture): [docs/reference.md](docs/reference.md)
- **Networking & TUN Vocabulary**: [CONTEXT.md](CONTEXT.md)
- **Build from Source** (requires Go 1.26+ and Node.js 22+):

```bash
make web
go build -o wisper .
./wisper
```

## License

MIT
