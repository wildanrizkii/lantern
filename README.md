<p align="center">
  <img src="web/public/favicon.svg" alt="lantern logo" width="64" height="64" />
</p>

<h1 align="center">lantern</h1>

<p align="center">
  Lightweight single-binary home server &amp; multi-server monitoring dashboard for Linux (Armbian / Ubuntu / Debian).
</p>

`lantern` embeds a Vite + React 19 UI directly into a single static Go binary (`CGO_ENABLED=0`), so the server needs no Node.js runtime, no Nginx, and no external database. Tested 24/7 on a ZTE B860H AArch64 TV box.

## Features

- **App Shell & Multi-View Dashboard**: Collapsible sidebar with active-node storage bar, sticky top bar with centralized global **Node Switcher** (per-node data isolation with STB/VPS role icons), online summary, auto-refresh selector, interactive notifications popover, and light/dark theme toggle.
  - **10 operational views**: `Overview`, `Servers`, `VPS Monitoring`, `STB Monitoring`, `Network`, `Storage`, `Docker Containers`, `Services`, `Alerts & Events`, and `Settings`.
  - **3 preserved utility views**: `Backups`, `SMART Health`, and `Audit Log`.
- **Multi-Server Hub + Agent (`v2`)**: Run one binary in `--mode=hub` (default) to monitor the local box and `--mode=agent` on remote VPS or STB nodes (~8 to 12 MB RAM, outbound push every 15s, no inbound ports required).
  - Switch between nodes from the top bar switcher, assign `stb` or `vps` roles when adding nodes, rename or remove nodes with confirmation dialogs, rotate per-node bearer tokens, and copy ready-to-run `systemd` install commands (with HTTP clipboard fallback).
  - Interactive waiting card displays the setup command and token rotation directly when a remote node has not reported yet.
- **System & Per-Core Telemetry**: CPU usage, per-core load, frequency (`scaling_cur_freq`), load average, RAM and zram, SoC temperature, uptime, eMMC/HDD storage bars, active LAN/Tailscale IPs, and ICMP ping latency (`1.1.1.1`).
- **Real-time & Historical Charts**: CPU/Memory, SoC/HDD temperature, Disk I/O (`/dev/sda` read/write KB/s), and Network traffic (RX/TX KB/s) with `1h` / `6h` / `24h` / `7d` range filters.
- **USB & Storage Safeguards**: Kernel `dmesg` watchdog tracking USB resets and I/O errors, plus read-only (`ro`) vs read-write (`rw`) mount detection for `/mnt/storage`.
- **Docker Monitor**: Container state, per-container CPU and memory usage (`docker stats --no-stream`), log viewer modal (last 80 lines), and restart/control actions with PIN re-authentication when enabled.
- **Core Services**: Live `systemctl is-active` status for key `systemd` units (`docker`, `ssh`, `b860h-panel`, backup timers), service probes, restart/log controls, and unit management in Settings.
- **HDD SMART Health**: Overall pass/fail status, drive temperature, power-on hours, power cycles, bad-sector counters, attribute table, long-term `Load_Cycle_Count` / temperature trend charts, and self-test history.
- **SMART Self-Test Controls**: Trigger `short` (~2 min) or `long` (~103 min) self-tests or abort an active test, gated behind a confirmation dialog with server-side PIN/password re-authentication.
- **PostgreSQL Backup Manager**: Track `daily` and `weekly` `.sql.zst` archives, backup size trend line chart, filename/date search, estimated disk runway, `zstd -t` integrity verification, file downloads, edit `systemd` schedule and retention settings, manual backup trigger, VPS TCP/SSH reachability check, backup log, and Telegram notification log.
- **Alerts, Events & Telegram Watchdog**: In-app alert timeline with severity filters and alert acknowledgment, plus customizable Telegram notifications (`backup_success`, `backup_failure`, SoC temp, HDD temp, eMMC usage, unmounted/read-only storage, USB resets, SMART bad sectors, VPS unreachable, remote node offline) with 5-minute evaluation, 1-hour cooldown, and a one-click Test button.
- **Security & Audit Trail**: Optional salted password/PIN sign-in (`HttpOnly; SameSite=Lax` cookie), per-node hashed bearer tokens (`ConstantTimeCompare`), 5-attempt / 5-minute rate limiting, CSRF `Origin` checks, strict path-containment and input validation, CSP/security headers, self-hosted `Inter` & `Spline Sans Mono` fonts (preloaded with `font-display: block`), and a rolling 200-entry audit log.

## Stack

- **Backend**: Go stdlib (`net/http`, `embed`, `crypto/*`), zero CGo dependencies, JSON file persistence.
- **Frontend**: Vite 7, React 19, TypeScript, Tailwind CSS v4, Radix UI (`Select`, `Dialog`, `Slot`), Recharts, TanStack Query, Lucide icons, Sonner toast notifications.

## Repository Structure

```text
.
├── .github/workflows/deploy.yml   # GitHub Actions build (ARM64 + AMD64) & Tailscale deploy
├── main.go                        # HTTP server bootstrap, hub/agent mode switch & SPA embed
├── routes_auth.go                 # Auth & audit HTTP routes
├── routes_nodes.go                # Agent ingest, node CRUD, fleet, overview & history routes
├── routes_system.go               # Services, Docker, SMART & quick links routes
├── routes_ops.go                  # Alerts, backups & notifications routes
├── types.go                       # Shared Go data structs & Config
├── collector.go                   # Collector lifecycle, history & overview assembly
├── collector_proc.go              # Linux /proc & /sys metric parsers and watchdog
├── collector_network.go           # Network interfaces, VPS check & service probes
├── collector_backup.go            # Backup & timer log collectors
├── collector_demo.go              # Demo telemetry generator (Windows/macOS)
├── collector_docker.go            # Docker stats, logs & actions
├── collector_smart.go             # SMART health & self-test collectors
├── lantern_test.go                # Go unit & API tests
├── nodes.go                       # Multi-server NodeStore, roles, tokens & history
├── agent.go                       # Lightweight --mode=agent metric pusher
├── notifications.go               # Telegram settings, alerts ack & watchdog loop
├── security.go                    # Session auth, rate limiter, audit log, headers
├── disk_linux.go / disk_other.go  # Platform-specific statfs helper
└── web/                           # Vite + React 19 dashboard UI (embedded at build)
    ├── public/favicon.svg         # lantern vector logo & favicon
    └── src/
        ├── lib/                   # Shared API client, agent snippet builder & utils
        └── components/            # layout/, ui/, shared/, features/, views/
```

## Local Development

Running on Windows or macOS automatically serves sample **DEMO** data so you can preview and develop the UI without a Linux host.

**Terminal 1 (Go API — PowerShell):**
```powershell
$env:PANEL_ADDR="127.0.0.1:8090"
$env:PANEL_DATA_DIR="./data"
go run .
```

**Terminal 1 (Go API — Bash / Zsh / Linux / macOS):**
```bash
PANEL_ADDR=127.0.0.1:8090 PANEL_DATA_DIR=./data go run .
```

**Terminal 1 (Go API — Command Prompt / CMD):**
```cmd
set PANEL_ADDR=127.0.0.1:8090
set PANEL_DATA_DIR=./data
go run .
```

**Terminal 2 (Vite dev server):**
```bash
cd web
npm install
npm run dev
```

Open `http://localhost:5173`. Vite proxies `/api/*` requests to `http://127.0.0.1:8090`.

## Build Single Binaries

```bash
cd web && npm ci && npm run build && cd ..

# Hub (Linux ARM64)
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/b860h-panel-linux-arm64 .

# Agent (Linux AMD64)
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/lantern-agent-linux-amd64 .
```

## Environment Variables (Hub)

| Variable | Default | Description |
| --- | --- | --- |
| `LANTERN_MODE` | `hub` | Run mode: `hub` or `agent` |
| `PANEL_ADDR` | `:8095` | Listen address and port |
| `PANEL_DATA_DIR` | `/mnt/storage/apps/b860h-panel` | Directory for history, nodes, alerts, and audit JSON files |
| `PANEL_PASSWORD` | *(empty)* | Enables login and re-auth when set |
| `PANEL_COOKIE_SECURE` | `0` | Set to `1` when served behind HTTPS |
| `PANEL_MOUNT_POINT` | `/mnt/storage` | External storage mount path |
| `PANEL_BACKUP_ROOT` | `/mnt/storage/backups/adora` | Root directory containing `daily/` and `weekly/` |
| `PANEL_BACKUP_LOG` | `/mnt/storage/backups/logs/pg-backup.log` | Path to backup execution log |
| `PANEL_TELEGRAM_LOG` | `/mnt/storage/backups/logs/telegram.log` | Path to Telegram notification JSONL log |
| `PANEL_BACKUP_ENV` | `/etc/backup-vps.env` | Env file with retention, Telegram, and VPS endpoint |
| `PANEL_TIMER_PATH` | `/etc/systemd/system/backup-vps-pg.timer` | `systemd` timer unit file |
| `PANEL_SMART_DEVICE` | `/dev/sda` | Target disk passed to `smartctl` |
| `PANEL_DB_NAME` | `adora_dev` | Display name of backed-up database |

## Environment Variables (Agent)

| Variable | Required | Description |
| --- | --- | --- |
| `LANTERN_MODE` | Yes | Set to `agent` |
| `LANTERN_HUB_URL` | Yes | Hub base URL (e.g. `http://100.95.63.76:8095`) |
| `LANTERN_NODE_ID` | Yes | Registered node ID (e.g. `vps-adora`) |
| `LANTERN_NODE_TOKEN` | Yes | One-time 64-char bearer token from Hub |
| `LANTERN_INTERVAL_SEC` | No (`15`) | Push interval in seconds (`5` to `300`) |

## Deploy Hub with `systemd`

1. Upload the ARM64 binary to `/usr/local/bin/b860h-panel` and run `chmod +x`.
2. Create `/etc/b860h-panel.env` (`chmod 600`):
   ```ini
   PANEL_ADDR=:8095
   PANEL_DATA_DIR=/mnt/storage/apps/b860h-panel
   PANEL_PASSWORD=change-this-strong-pin
   ```
3. Create `/etc/systemd/system/b860h-panel.service`:
   ```ini
   [Unit]
   Description=lantern Home Server Dashboard
   After=network-online.target local-fs.target

   [Service]
   Type=simple
   ExecStart=/usr/local/bin/b860h-panel
   EnvironmentFile=/etc/b860h-panel.env
   Restart=always
   RestartSec=5

   [Install]
   WantedBy=multi-user.target
   ```
4. Start the service:
   ```bash
   systemctl daemon-reload
   systemctl enable --now b860h-panel
   ```

## Deploy Remote Agent

1. In the Hub UI, click **Add Node**, enter a Node ID (e.g. `vps-adora`), and copy the generated `systemd` setup command.
2. Upload `lantern-agent-linux-amd64` (from `dist/` or the GitHub Actions artifact) to `/usr/local/bin/lantern-agent` on the remote server and run `chmod +x`.
3. Paste and run the copied `systemd` setup command on the remote server.

## CI/CD (GitHub Actions + Tailscale)

Pushes to `main` trigger `.github/workflows/deploy.yml`, which builds the frontend, cross-compiles both `linux/arm64` (Hub) and `linux/amd64` (Agent artifact), joins Tailscale ephemerally, uploads the Hub binary to `/tmp/b860h-panel`, replaces `/usr/local/bin/b860h-panel`, and restarts the service.

Configure these repository secrets:

- `TS_AUTHKEY`: Ephemeral Tailscale auth key
- `STB_HOST`: Tailscale IP or hostname of the server
- `STB_USER`: SSH user (e.g. `root`)
- `STB_PORT`: SSH port (default `22`)
- `STB_SSH_KEY`: Private SSH key authorized on the server

## Security Notes

- Always set `PANEL_PASSWORD` if the panel is reachable beyond a trusted LAN.
- Set `PANEL_COOKIE_SECURE=1` when exposing behind HTTPS (reverse proxy or tunnel).
- Use Tailscale or HTTPS between remote agents and the Hub.
- File downloads are restricted to `daily/` and `weekly/` `.sql.zst` files with path-containment checks.
- Starting SMART self-tests requires re-entering the configured password or PIN, verified server-side.

## License

MIT
