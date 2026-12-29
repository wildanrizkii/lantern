package main

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"strconv"
)

func registerAuthRoutes(mux *http.ServeMux, d *serverDeps) {
	mux.HandleFunc("GET /api/auth/status", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"auth_enabled":  d.security.Enabled(),
			"authenticated": d.security.IsAuthenticated(r),
		})
	})

	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		if !d.security.isSameOrigin(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin not allowed"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Password string `json:"password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		status, err := d.security.Login(w, r, body.Password)
		if err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		if !d.security.isSameOrigin(r) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "origin not allowed"})
			return
		}
		d.security.Logout(w, r)
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	mux.HandleFunc("GET /api/auth/settings", d.guard(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{
			"auth_enabled": d.security.Enabled(),
			"has_password": d.security.HasPassword(),
		})
	}))

	mux.HandleFunc("POST /api/auth/password", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			CurrentPassword string `json:"current_password"`
			NewPassword     string `json:"new_password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		status, err := d.security.ChangePassword(w, r, body.CurrentPassword, body.NewPassword)
		if err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":       "ok",
			"auth_enabled": d.security.Enabled(),
			"has_password": d.security.HasPassword(),
		})
	}))

	mux.HandleFunc("POST /api/auth/toggle", d.guard(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var body struct {
			Enabled         bool   `json:"enabled"`
			CurrentPassword string `json:"current_password"`
			NewPassword     string `json:"new_password"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid payload"})
			return
		}
		status, err := d.security.SetAuthEnabled(w, r, body.Enabled, body.CurrentPassword, body.NewPassword)
		if err != nil {
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":       "ok",
			"auth_enabled": d.security.Enabled(),
			"has_password": d.security.HasPassword(),
		})
	}))

	mux.HandleFunc("GET /api/audit", d.guard(func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if page > 0 || limit > 0 {
			writeJSON(w, http.StatusOK, d.security.GetAuditPage(page, limit))
			return
		}
		writeJSON(w, http.StatusOK, d.security.GetAudit())
	}))

	mux.HandleFunc("GET /api/audit/export", d.guard(func(w http.ResponseWriter, r *http.Request) {
		entries := d.security.GetAudit()
		if r.URL.Query().Get("format") == "csv" {
			w.Header().Set("Content-Type", "text/csv; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="lantern-audit.csv"`)
			cw := csv.NewWriter(w)
			_ = cw.Write([]string{"time", "action", "status", "ip", "details"})
			for _, e := range entries {
				_ = cw.Write([]string{csvSafe(e.Time), csvSafe(e.Action), csvSafe(e.Status), csvSafe(e.IP), csvSafe(e.Details)})
			}
			cw.Flush()
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="lantern-audit.json"`)
		writeJSON(w, http.StatusOK, entries)
	}))
}
