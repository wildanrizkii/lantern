package main

import (
	"encoding/json"
	"net/http"
	"strings"
)

func registerNodeRoutes(mux *http.ServeMux, d *serverDeps) {
	mux.HandleFunc("POST /api/agents/report", func(w http.ResponseWriter, r *http.Request) {
		if !d.security.AllowAgentReport(d.security.ClientIP(r)) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "rate limit exceeded"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 131072)
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		var payload AgentReportPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		if payload.AgentVersion != "" && payload.Overview.AgentVersion == "" {
			payload.Overview.AgentVersion = payload.AgentVersion
		}
		if err := d.nodeStore.VerifyAndIngest(payload.NodeID, token, payload.Overview); err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /api/nodes", d.guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, d.nodeStore.ListNodes(d.collector.GetOverview()))
	}))

	mux.HandleFunc("GET /api/fleet", d.guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"nodes": d.nodeStore.ListFleet(d.collector.GetOverview()),
		})
	}))

	mux.HandleFunc("POST /api/nodes", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			Role string `json:"role"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		rec, token, err := d.nodeStore.CreateNodeWithRole(body.ID, body.Name, body.Role)
		if err != nil {
			d.security.RecordAudit(r, "node_create", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "node_create", "ok", "Created remote node "+rec.ID+" ("+rec.Role+")")
		writeJSON(w, http.StatusCreated, map[string]any{
			"id":    rec.ID,
			"name":  rec.Name,
			"role":  rec.Role,
			"token": token,
		})
	}))

	mux.HandleFunc("PATCH /api/nodes/{id}", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Name string `json:"name"`
			Role string `json:"role"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		rec, err := d.nodeStore.UpdateNode(r.PathValue("id"), body.Name, body.Role)
		if err != nil {
			d.security.RecordAudit(r, "node_rename", "fail", err.Error())
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "node_rename", "ok", rec.ID+" -> "+rec.Name)
		writeJSON(w, http.StatusOK, map[string]string{"id": rec.ID, "name": rec.Name, "role": rec.Role})
	}))

	mux.HandleFunc("POST /api/nodes/{id}/rotate", d.guard(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		rec, token, err := d.nodeStore.RotateToken(id)
		if err != nil {
			d.security.RecordAudit(r, "node_token_rotate", "fail", id+": "+err.Error())
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "node_token_rotate", "ok", "Rotated token for "+rec.ID)
		writeJSON(w, http.StatusOK, map[string]any{
			"id":    rec.ID,
			"name":  rec.Name,
			"token": token,
		})
	}))

	mux.HandleFunc("DELETE /api/nodes/{id}", d.guard(func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if err := d.nodeStore.DeleteNode(id); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
			return
		}
		d.security.RecordAudit(r, "node_delete", "ok", "Removed remote node "+id)
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	}))

	mux.HandleFunc("GET /api/overview", d.guard(func(w http.ResponseWriter, r *http.Request) {
		nodeID := strings.TrimSpace(r.URL.Query().Get("node"))
		if nodeID != "" && nodeID != "local" {
			ov, ok := d.nodeStore.GetOverview(nodeID)
			if !ok {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "waiting for first agent report"})
				return
			}
			writeJSON(w, http.StatusOK, ov)
			return
		}
		writeJSON(w, http.StatusOK, d.collector.GetOverview())
	}))

	mux.HandleFunc("GET /api/processes", d.guard(func(w http.ResponseWriter, r *http.Request) {
		nodeID := strings.TrimSpace(r.URL.Query().Get("node"))
		sortBy := strings.TrimSpace(r.URL.Query().Get("sort"))
		var procs []ProcessInfo
		if nodeID != "" && nodeID != "local" {
			ov, ok := d.nodeStore.GetOverview(nodeID)
			if !ok {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "waiting for first agent report"})
				return
			}
			procs = ov.TopProcesses
		} else {
			procs = d.collector.readTopProcessesCached()
		}
		writeJSON(w, http.StatusOK, sortProcesses(procs, sortBy))
	}))

	mux.HandleFunc("GET /api/history", d.guard(func(w http.ResponseWriter, r *http.Request) {
		rng := r.URL.Query().Get("range")
		if rng == "" {
			rng = "24h"
		}
		nodeID := strings.TrimSpace(r.URL.Query().Get("node"))
		if nodeID != "" && nodeID != "local" {
			writeJSON(w, http.StatusOK, d.nodeStore.GetHistory(nodeID, rng))
			return
		}
		writeJSON(w, http.StatusOK, d.collector.GetHistory(rng))
	}))
}
