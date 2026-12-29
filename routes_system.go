package main

import (
	"encoding/json"
	"net/http"
	"strconv"
)

func registerSystemRoutes(mux *http.ServeMux, d *serverDeps) {
	mux.HandleFunc("POST /api/services/probe", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Kind   string `json:"kind"`
			Target string `json:"target"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		allowedIPs := d.nodeStore.KnownNodeIPs(d.collector.GetOverview())
		res, err := d.collector.ProbeService(body.Kind, body.Target, allowedIPs)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	}))

	mux.HandleFunc("GET /api/services/config", d.guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"units": d.collector.GetServiceUnits()})
	}))

	mux.HandleFunc("POST /api/services/config", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 8192)
		var body struct {
			Units []string `json:"units"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		saved, err := d.collector.SaveServiceUnits(body.Units)
		if err != nil {
			d.security.RecordAudit(r, "services_config", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "services_config", "ok", "Updated monitored units ("+strconv.Itoa(len(saved))+")")
		writeJSON(w, http.StatusOK, map[string]any{"units": saved})
	}))

	mux.HandleFunc("GET /api/services/logs", d.guard(func(w http.ResponseWriter, r *http.Request) {
		unit := r.URL.Query().Get("unit")
		tail, _ := strconv.Atoi(r.URL.Query().Get("tail"))
		lines, err := d.collector.GetServiceLogs(unit, tail)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"unit": unit, "lines": lines})
	}))

	mux.HandleFunc("POST /api/services/restart", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Unit     string `json:"unit"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if status, err := d.security.VerifyPassword(r, body.Password); err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if err := d.collector.RestartService(body.Unit); err != nil {
			d.security.RecordAudit(r, "service_restart", "fail", body.Unit+": "+err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "service_restart", "ok", body.Unit)
		writeJSON(w, http.StatusOK, map[string]string{"status": "restarted"})
	}))

	mux.HandleFunc("GET /api/smart", d.guard(func(w http.ResponseWriter, r *http.Request) {
		force := r.URL.Query().Get("refresh") == "1"
		writeJSON(w, http.StatusOK, d.collector.GetSmart(force))
	}))

	mux.HandleFunc("POST /api/smart/test", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Type     string `json:"type"`
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if status, err := d.security.VerifyPassword(r, body.Password); err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if err := d.collector.StartSmartTest(body.Type); err != nil {
			d.security.RecordAudit(r, "smart_test_start", "fail", body.Type+": "+err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "smart_test_start", "ok", "SMART "+body.Type+" self-test started")
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "started", "type": body.Type})
	}))

	mux.HandleFunc("POST /api/smart/abort", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Password string `json:"password"`
		}
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		if status, err := d.security.VerifyPassword(r, body.Password); err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		if err := d.collector.AbortSmartTest(); err != nil {
			d.security.RecordAudit(r, "smart_test_abort", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "smart_test_abort", "ok", "SMART self-test aborted")
		writeJSON(w, http.StatusOK, map[string]string{"status": "aborted"})
	}))

	mux.HandleFunc("GET /api/docker/logs", d.guard(func(w http.ResponseWriter, r *http.Request) {
		name := r.URL.Query().Get("container")
		tail, _ := strconv.Atoi(r.URL.Query().Get("tail"))
		lines, err := d.collector.GetDockerLogs(name, tail)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"container": name, "lines": lines})
	}))

	mux.HandleFunc("POST /api/docker/action", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Container string `json:"container"`
			Action    string `json:"action"`
			Password  string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if body.Action == "stop" || body.Action == "restart" {
			if status, err := d.security.VerifyPassword(r, body.Password); err != nil {
				writeJSON(w, status, map[string]string{"error": err.Error()})
				return
			}
		}
		if err := d.collector.DockerAction(body.Container, body.Action); err != nil {
			d.security.RecordAudit(r, "docker_"+body.Action, "fail", body.Container+": "+err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "docker_"+body.Action, "ok", body.Container)
		writeJSON(w, http.StatusOK, map[string]string{"status": body.Action})
	}))

	mux.HandleFunc("GET /api/links", d.guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, d.collector.GetQuickLinks())
	}))

	mux.HandleFunc("POST /api/links", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 16384)
		var links []QuickLink
		if err := json.NewDecoder(r.Body).Decode(&links); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		for _, l := range links {
			if !isSafeHTTPURL(l.URL) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "URL must start with http:// or https://"})
				return
			}
		}
		_ = d.collector.SaveQuickLinks(links)
		d.security.RecordAudit(r, "links_update", "ok", strconv.Itoa(len(links))+" links")
		writeJSON(w, http.StatusOK, links)
	}))
}
