package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func nextBackoff(failures int, base time.Duration) time.Duration {
	if failures <= 0 {
		return base
	}
	delay := 5 * time.Second
	for i := 1; i < failures && delay < 60*time.Second; i++ {
		delay *= 2
	}
	if delay > 60*time.Second {
		return 60 * time.Second
	}
	return delay
}

func runAgent(ctx context.Context) {
	hubURL := strings.TrimRight(strings.TrimSpace(os.Getenv("LANTERN_HUB_URL")), "/")
	nodeID := strings.TrimSpace(os.Getenv("LANTERN_NODE_ID"))
	token := strings.TrimSpace(os.Getenv("LANTERN_NODE_TOKEN"))
	intervalSec := 15
	if v := strings.TrimSpace(os.Getenv("LANTERN_INTERVAL_SEC")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 5 && n <= 300 {
			intervalSec = n
		}
	}

	if hubURL == "" || nodeID == "" || token == "" {
		log.Fatalf("agent mode requires LANTERN_HUB_URL, LANTERN_NODE_ID, and LANTERN_NODE_TOKEN")
	}

	cfg := Config{
		MountPoint: envOr("PANEL_MOUNT_POINT", "/"),
	}
	collector := NewCollector(cfg)
	client := &http.Client{Timeout: 10 * time.Second}
	endpoint := hubURL + "/api/agents/report"
	baseInterval := time.Duration(intervalSec) * time.Second

	log.Printf("lantern agent %s started (node=%s, hub=%s, interval=%ds)", AppVersion, nodeID, endpoint, intervalSec)

	push := func() bool {
		ov := collector.GetOverview()
		ov.AgentVersion = AppVersion
		payload := AgentReportPayload{
			NodeID:       nodeID,
			AgentVersion: AppVersion,
			Overview:     ov,
		}
		b, err := json.Marshal(payload)
		if err != nil {
			log.Printf("agent marshal error: %v", err)
			return false
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
		if err != nil {
			log.Printf("agent request error: %v", err)
			return false
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := client.Do(req)
		if err != nil {
			log.Printf("agent push failed: %v", err)
			return false
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			log.Printf("agent push rejected: HTTP %d", resp.StatusCode)
			return false
		}
		return true
	}

	// Prime CPU/network delta counters before first real report
	_ = collector.GetOverview()
	time.Sleep(1 * time.Second)

	failures := 0
	if !push() {
		failures = 1
	}

	for {
		delay := nextBackoff(failures, baseInterval)
		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			log.Printf("lantern agent stopped")
			return
		case <-timer.C:
			if push() {
				failures = 0
			} else {
				failures++
			}
		}
	}
}
