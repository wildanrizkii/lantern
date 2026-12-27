# lantern

Lightweight home server monitoring dashboard for Armbian / Linux boxes (tested on a ZTE B860H AArch64 TV box running 24/7).

`lantern` embeds a Vite + React 19 UI directly into a single static Go binary (`CGO_ENABLED=0`), so the server needs no Node.js runtime, no Nginx, and no external database.

## Features

- **System Overview**: CPU usage and frequency (`scaling_cur_freq`), load average, RAM and zram, SoC temperature, uptime, eMMC/HDD storage bars, active LAN/Tailscale IPs, and ICMP ping latency (`1.1.1.1`).
- **Real-time & Historical Charts**: CPU/Memory, SoC/HDD temperature, Disk I/O (`/dev/sda` read/write KB/s), and Network traffic (RX/TX KB/s) with `1h` / `6h` / `24h` range filters.
- **USB & Storage Safeguards**: Kernel `dmesg` watchdog tracking USB resets and I/O errors, plus read-only (`ro`) vs read-write (`rw`) mount detection for `/mnt/storage`.
- **Docker Monitor**: Container state, per-container CPU and memory usage (`docker stats --no-stream`), log viewer modal (last 80 lines), and restart action.
- **Core Services**: Live `systemctl is-active` status for key `systemd` units (`docker`, `ssh`, `b860h-panel`, backup timers).
- **HDD SMART Health**: Overall pass/fail status, drive temperature, power-on hours, power cycles, bad-sector counters, attribute table, long-term `Load_Cycle_Count` / temperature trend charts, and self-test history.
- **SMART Self-Test Controls**: Trigger `short` (~2 min) or `long` (~103 min) self-tests or abort an active test, gated behind a confirmation dialog with server-side PIN/password re-authentication.
- **PostgreSQL Backup Manager**: Track `daily` and `weekly` `.sql.zst` archives, backup size trend line chart, filename/date search, estimated disk runway, `zstd -t` integrity verification, file downloads, edit `systemd` schedule and retention settings, manual backup trigger, backup log, and Telegram notification log.
- **Security & Audit Trail**: Optional salted password/PIN sign-in (`HttpOnly; SameSite=Lax` cookie), 5-attempt / 5-minute rate limiting, CSRF `Origin` checks, strict path-containment and input validation, CSP/security headers, and a rolling 200-entry audit log.

## Stack

- **Backend**: Go stdlib (`net/http`, `embed`, `crypto/*`), zero CGo dependencies, JSON file persistence.
- **Frontend**: Vite 7, React 19, TypeScript, Tailwind CSS v4, Radix UI (`Select`, `Dialog`, `Slot`), Recharts, TanStack Query, Lucide icons, Sonner toast notifications.

## Repository Structure

```text
.
├── .github/workflows/deploy.yml   # GitHub Actions build & Tailscale deploy
├── main.go                        # HTTP server, routes, auth & security guards
├── collector.go                   # Linux metric, SMART, Docker, backup collectors
├── security.go                    # Session auth, rate limiter, audit log, headers
├── disk_linux.go / disk_other.go  # Platform-specific statfs helper
└── web/                           # Vite + React 19 dashboard UI (embedded at build)
```

## Local Development

Running on Windows or macOS automatically serves sample **DEMO** data so you can preview and develop the UI without a Linux host.

**Terminal 1 (Go API):**
```bash
PANEL_ADDR=127.0.0.1:8090 PANEL_DATA_DIR=./data go run .
```

**Terminal 2 (Vite dev server):**
```bash
cd web
npm install
npm run dev
```

Open `http://localhost:5173`. Vite proxies `/api/*` requests to `http://127.0.0.1:8090`.

## Build Single Binary (Linux ARM64)

```bash
cd web && npm ci && npm run build && cd ..
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/b860h-panel-linux-arm64 .
```

## Environment Variables

| Variable | Default | Description |
| --- | --- | --- |
| `PANEL_ADDR` | `:8095` | Listen address and port |
| `PANEL_DATA_DIR` | `/mnt/storage/apps/b860h-panel` | Directory for history and audit JSON files |
| `PANEL_PASSWORD` | *(empty)* | Enables login and re-auth when set |
| `PANEL_COOKIE_SECURE` | `0` | Set to `1` when served behind HTTPS |
| `PANEL_MOUNT_POINT` | `/mnt/storage` | External storage mount path |
| `PANEL_BACKUP_ROOT` | `/mnt/storage/backups/adora` | Root directory containing `daily/` and `weekly/` |
| `PANEL_BACKUP_LOG` | `/mnt/storage/backups/logs/pg-backup.log` | Path to backup execution log |
| `PANEL_TELEGRAM_LOG` | `/mnt/storage/backups/logs/telegram.log` | Path to Telegram notification JSONL log |
| `PANEL_BACKUP_ENV` | `/etc/backup-vps.env` | Env file with retention & VPS endpoint |
| `PANEL_TIMER_PATH` | `/etc/systemd/system/backup-vps-pg.timer` | `systemd` timer unit file |
| `PANEL_SMART_DEVICE` | `/dev/sda` | Target disk passed to `smartctl` |
| `PANEL_DB_NAME` | `adora_dev` | Display name of backed-up database |

## Deploy with `systemd`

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

## CI/CD (GitHub Actions + Tailscale)

Pushes to `main` trigger `.github/workflows/deploy.yml`, which builds the frontend, cross-compiles the static ARM64 binary, joins Tailscale ephemerally, uploads to `/tmp/b860h-panel`, replaces `/usr/local/bin/b860h-panel`, and restarts the service.

Configure these repository secrets:

- `TS_AUTHKEY`: Ephemeral Tailscale auth key
- `STB_HOST`: Tailscale IP or hostname of the server
- `STB_USER`: SSH user (e.g. `root`)
- `STB_PORT`: SSH port (default `22`)
- `STB_SSH_KEY`: Private SSH key authorized on the server

## Security Notes

- Always set `PANEL_PASSWORD` if the panel is reachable beyond a trusted LAN.
- Set `PANEL_COOKIE_SECURE=1` when exposing behind HTTPS (reverse proxy or tunnel).
- File downloads are restricted to `daily/` and `weekly/` `.sql.zst` files with path-containment checks.
- Starting SMART self-tests requires re-entering the configured password or PIN, verified server-side.

## License

MIT
