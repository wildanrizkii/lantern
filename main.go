package main

import (
	"context"
	"embed"
	"encoding/json"
	"flag"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

//go:embed all:web/dist
var embeddedWeb embed.FS

type serverDeps struct {
	cfg       Config
	security  *SecurityManager
	collector *Collector
	nodeStore *NodeStore
	notifier  *Notifier
}

func (d *serverDeps) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && !d.security.isSameOrigin(r) {
			d.security.RecordAudit(r, "csrf_blocked", "warn", r.Method+" "+r.URL.Path)
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin not allowed"})
			return
		}
		if !d.security.IsAuthenticated(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}

func envCSV(key string) []string {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	var out []string
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func main() {
	mode := flag.String("mode", envOr("LANTERN_MODE", "hub"), "run mode: hub or agent")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if strings.EqualFold(*mode, "agent") {
		runAgent(ctx)
		return
	}

	dataDir := envOr("PANEL_DATA_DIR", "/var/lib/lantern")
	cfg := Config{
		ListenAddr:  envOr("PANEL_ADDR", ":8095"),
		DataDir:     dataDir,
		MountPoint:  envOr("PANEL_MOUNT_POINT", "/mnt/storage"),
		BackupRoot:  envOr("PANEL_BACKUP_ROOT", "/mnt/storage/backups/adora"),
		BackupLog:   envOr("PANEL_BACKUP_LOG", "/mnt/storage/backups/logs/pg-backup.log"),
		TelegramLog: envOr("PANEL_TELEGRAM_LOG", "/mnt/storage/backups/logs/telegram.log"),
		EnvFile:     envOr("PANEL_BACKUP_ENV", "/etc/backup-vps.env"),
		TimerPath:   envOr("PANEL_TIMER_PATH", "/etc/systemd/system/backup-vps-pg.timer"),
		SmartDevice: envOr("PANEL_SMART_DEVICE", "/dev/sda"),
		TimerUnit:   envOr("PANEL_TIMER_UNIT", "backup-vps-pg.timer"),
		ServiceUnit: envOr("PANEL_SERVICE_UNIT", "backup-vps-pg.service"),
		DBName:      envOr("PANEL_DB_NAME", "adora_dev"),
		DailyKeep:   envInt("PANEL_DAILY_KEEP", 30),
		WeeklyKeep:  envInt("PANEL_WEEKLY_KEEP", 84),
		PanelToken:  envOr("PANEL_TOKEN", ""),
		Services:    envCSV("PANEL_SERVICES"),
	}

	panelPassword := envOr("PANEL_PASSWORD", cfg.PanelToken)
	cookieSecure := envOr("PANEL_COOKIE_SECURE", "0") == "1"
	security := NewSecurityManager(panelPassword, filepath.Join(dataDir, "audit.json"), cookieSecure)
	security.SetTrustedProxies(envCSV("PANEL_TRUSTED_PROXIES"))
	collector := NewCollector(cfg)
	nodeStore := NewNodeStore(dataDir)
	notifier := NewNotifier(cfg, collector, nodeStore)

	go collector.Start(ctx)
	go notifier.Start(ctx)

	deps := &serverDeps{
		cfg:       cfg,
		security:  security,
		collector: collector,
		nodeStore: nodeStore,
		notifier:  notifier,
	}

	mux := http.NewServeMux()
	registerAuthRoutes(mux, deps)
	registerNodeRoutes(mux, deps)
	registerSystemRoutes(mux, deps)
	registerOpsRoutes(mux, deps)

	distFS, err := fs.Sub(embeddedWeb, "web/dist")
	if err != nil {
		log.Fatalf("embedded web/dist error: %v", err)
	}
	fileServer := http.FileServer(http.FS(distFS))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			http.NotFound(w, r)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" {
			if _, err := fs.Stat(distFS, path); err == nil {
				if strings.HasPrefix(path, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				fileServer.ServeHTTP(w, r)
				return
			}
		}
		r.URL.Path = "/"
		fileServer.ServeHTTP(w, r)
	})

	srv := &http.Server{
		Addr:         cfg.ListenAddr,
		Handler:      withSecurityHeaders(mux),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("lantern %s listening on %s (auth: %v, data: %s)", AppVersion, cfg.ListenAddr, security.Enabled(), cfg.DataDir)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	collector.FlushHistory()
	nodeStore.FlushHistories()
}

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}
