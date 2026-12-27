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

	log.Printf("lantern agent started (node=%s, hub=%s, interval=%ds)", nodeID, endpoint, intervalSec)

	push := func() {
		ov := collector.GetOverview()
		payload := AgentReportPayload{
			NodeID:   nodeID,
			Overview: ov,
		}
		b, err := json.Marshal(payload)
		if err != nil {
			log.Printf("agent marshal error: %v", err)
			return
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(b))
		if err != nil {
			log.Printf("agent request error: %v", err)
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+token)

		resp, err := client.Do(req)
		if err != nil {
			log.Printf("agent push failed: %v", err)
			return
		}
		_ = resp.Body.Close()
		if resp.StatusCode >= 300 {
			log.Printf("agent push rejected: HTTP %d", resp.StatusCode)
		}
	}

	// Prime CPU/network delta counters before first real report
	_ = collector.GetOverview()
	time.Sleep(1 * time.Second)
	push()

	ticker := time.NewTicker(time.Duration(intervalSec) * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			log.Printf("lantern agent stopped")
			return
		case <-ticker.C:
			push()
		}
	}
}
