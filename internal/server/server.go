// Package server wires the HTTP API and serves the embedded single-page UI.
//
// Everything is same-origin and local: the server binds a loopback address by
// default, guards every /api route with the session cookie, and serves the
// built Preact bundle from an embedded filesystem so the binary is the whole
// application.
package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"countnumbas/internal/auth"
	"countnumbas/internal/fx"
	"countnumbas/internal/store"
)

// Config is what main passes in.
type Config struct {
	Store *store.Store
	Auth  *auth.Manager
	// Assets is the built web/dist tree.
	Assets fs.FS
	// RequireAuth disables the password gate when false (dev only).
	RequireAuth bool
	Logger      *log.Logger
	// FX performs currency conversion. Nil disables the feature regardless of
	// the setting, so a test or a stripped build cannot reach the network.
	FX *fx.Client
}

// Server holds dependencies shared by all handlers.
type Server struct {
	store       *store.Store
	fx          *fx.Client
	auth        *auth.Manager
	assets      fs.FS
	requireAuth bool
	log         *log.Logger

	// saving serialises whole-ledger saves triggered by settings edits.
	saveMu sync.Mutex
}

// New builds a Server.
func New(cfg Config) *Server {
	lg := cfg.Logger
	if lg == nil {
		lg = log.Default()
	}
	return &Server{
		store:       cfg.Store,
		auth:        cfg.Auth,
		assets:      cfg.Assets,
		requireAuth: cfg.RequireAuth,
		log:         lg,
		fx:          cfg.FX,
	}
}

// Handler returns the fully routed http.Handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// --- public ---
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.handleLogout)
	mux.HandleFunc("GET /api/session", s.handleSession)

	// --- account ---
	mux.HandleFunc("POST /api/password", s.guard(s.handleChangePassword))

	// --- state ---
	mux.HandleFunc("GET /api/state", s.guard(s.handleState))
	mux.HandleFunc("GET /api/dashboard", s.guard(s.handleDashboard))
	mux.HandleFunc("GET /api/settings", s.guard(s.handleGetSettings))
	mux.HandleFunc("PUT /api/settings", s.guard(s.handlePutSettings))

	// --- audit trail ---
	mux.HandleFunc("GET /api/history", s.guard(s.handleHistory))
	mux.HandleFunc("GET /api/history/{collection}/{id}", s.guard(s.handleRecordHistory))
	mux.HandleFunc("POST /api/history/{seq}/undo", s.guard(s.handleUndo))

	// --- clients ---
	mux.HandleFunc("GET /api/clients", s.guard(s.handleListClients))
	mux.HandleFunc("POST /api/clients", s.guard(s.handleCreateClient))
	mux.HandleFunc("PUT /api/clients/{id}", s.guard(s.handleUpdateClient))
	mux.HandleFunc("DELETE /api/clients/{id}", s.guard(s.handleDeleteClient))

	// --- projects ---
	mux.HandleFunc("GET /api/projects", s.guard(s.handleListProjects))
	mux.HandleFunc("POST /api/projects", s.guard(s.handleCreateProject))
	mux.HandleFunc("PUT /api/projects/{id}", s.guard(s.handleUpdateProject))
	mux.HandleFunc("DELETE /api/projects/{id}", s.guard(s.handleDeleteProject))
	mux.HandleFunc("POST /api/projects/{id}/bill", s.guard(s.handleBillProject))

	// --- retainers ---
	mux.HandleFunc("GET /api/retainers", s.guard(s.handleListRetainers))
	mux.HandleFunc("POST /api/retainers", s.guard(s.handleCreateRetainer))
	mux.HandleFunc("PUT /api/retainers/{id}", s.guard(s.handleUpdateRetainer))
	mux.HandleFunc("DELETE /api/retainers/{id}", s.guard(s.handleDeleteRetainer))
	mux.HandleFunc("POST /api/retainers/{id}/toggle", s.guard(s.handleToggleRetainer))
	mux.HandleFunc("POST /api/retainers/run", s.guard(s.handleRunRetainers))

	// --- invoices ---
	mux.HandleFunc("GET /api/invoices", s.guard(s.handleListInvoices))
	mux.HandleFunc("POST /api/invoices", s.guard(s.handleCreateInvoice))
	mux.HandleFunc("PUT /api/invoices/{id}", s.guard(s.handleUpdateInvoice))
	mux.HandleFunc("DELETE /api/invoices/{id}", s.guard(s.handleDeleteInvoice))
	mux.HandleFunc("POST /api/invoices/{id}/status", s.guard(s.handleInvoiceStatus))

	// --- time ---
	mux.HandleFunc("GET /api/time", s.guard(s.handleListTime))
	mux.HandleFunc("POST /api/time", s.guard(s.handleCreateTime))
	mux.HandleFunc("PUT /api/time/{id}", s.guard(s.handleUpdateTime))
	mux.HandleFunc("DELETE /api/time/{id}", s.guard(s.handleDeleteTime))

	// --- expenses ---
	mux.HandleFunc("GET /api/expenses", s.guard(s.handleListExpenses))
	mux.HandleFunc("POST /api/expenses", s.guard(s.handleCreateExpense))
	mux.HandleFunc("PUT /api/expenses/{id}", s.guard(s.handleUpdateExpense))
	mux.HandleFunc("DELETE /api/expenses/{id}", s.guard(s.handleDeleteExpense))

	// --- reports ---
	mux.HandleFunc("GET /api/reports", s.guard(s.handleReportIndex))
	mux.HandleFunc("GET /api/reports/{id}", s.guard(s.handleReportPDF))

	// --- data ---
	mux.HandleFunc("GET /api/export", s.guard(s.handleExport))
	mux.HandleFunc("POST /api/import", s.guard(s.handleImport))
	mux.HandleFunc("GET /api/fx/rate", s.guard(s.handleFXRate))
	mux.HandleFunc("POST /api/demo", s.guard(s.handleSeedDemo))
	mux.HandleFunc("POST /api/wipe", s.guard(s.handleWipe))

	// --- static UI ---
	mux.HandleFunc("/", s.handleStatic)

	return s.withMiddleware(mux)
}

// ---------------------------------------------------------------------------
// Middleware
// ---------------------------------------------------------------------------

// withMiddleware adds request logging and hardening headers. The server is
// loopback-only, so this is about hygiene rather than defence in depth.
func (s *Server) withMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		h := rec.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		// Tag the store with the request that is about to mutate it, so every
		// journal entry can name its source. Cleared by Store.Write.
		s.store.SetSource(r.Method + " " + r.URL.Path)
		next.ServeHTTP(rec, r)
		if s.log != nil && strings.HasPrefix(r.URL.Path, "/api/") && rec.status >= 400 {
			s.log.Printf("%s %s → %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// guard rejects unauthenticated API calls with 401 so the UI can bounce to the
// login screen.
func (s *Server) guard(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.requireAuth {
			next(w, r)
			return
		}
		c, err := r.Cookie(auth.CookieName())
		if err != nil || !s.auth.ValidSession(c.Value) {
			// A stale session must also lock the store, not just reject the
			// request: otherwise the books stay decrypted in memory until the
			// process restarts, which defeats the point of the timeout.
			s.lockForIdle()
			writeErr(w, http.StatusUnauthorized, "session expired")
			return
		}
		// Activity pushes the idle deadline forward, so a working session never
		// expires mid-task while a forgotten one does.
		if refreshed := s.auth.RefreshSession(c.Value); refreshed != "" {
			http.SetCookie(w, &http.Cookie{
				Name:     auth.CookieName(),
				Value:    refreshed,
				Path:     "/",
				HttpOnly: true,
				SameSite: http.SameSiteStrictMode,
				MaxAge:   int((30 * 24 * time.Hour).Seconds()),
			})
		}
		next(w, r)
	}
}

// lockForIdle seals the store when its session has lapsed. It is safe to call
// repeatedly: Lock on an unencrypted or already-locked store is a no-op the
// callers do not need to guard.
func (s *Server) lockForIdle() {
	if s.auth.Idle() <= 0 {
		return
	}
	if s.store.Encrypted() {
		s.store.Lock()
	}
}

func (s *Server) isAuthed(r *http.Request) bool {
	c, err := r.Cookie(auth.CookieName())
	if err != nil {
		return false
	}
	return s.auth.ValidSession(c.Value)
}

// clientIP is the remote address without the port; used for the login
// throttle.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---------------------------------------------------------------------------
// JSON helpers
// ---------------------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)

	// Marshal first so nil slices can be normalised before anything is sent.
	// Go encodes a nil slice as `null`, but the UI treats these fields as
	// arrays and calls `.length`/`.map` on them: one empty collection was
	// enough to blank every page in the app.
	body, err := json.Marshal(v)
	if err != nil {
		return
	}
	body = nullSlicesToEmpty(body)

	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(json.RawMessage(body))
}

// nullSlicesToEmpty rewrites `null` where the client expects an array.
//
// Only the value positions that can hold a collection are rewritten — a bare
// `null` object field (insights.concentration, for example) is meaningful and
// must stay null so the UI can test for absence.
func nullSlicesToEmpty(body []byte) []byte {
	// Field names whose null means "empty collection" rather than "absent".
	names := []string{
		"clients", "projects", "retainers", "invoices", "expenses", "time",
		"series", "recentInvoices", "topClients", "activeRetainers",
		"staleRetainers", "marginDrain", "months", "categories",
		"changes", "created", "invoiceNumbers", "buckets", "rows",
		"daily", "entries", "items", "lines", "warnings", "missing",
	}
	out := body
	for _, n := range names {
		key := []byte(`"` + n + `":null`)
		rep := []byte(`"` + n + `":[]`)
		out = bytes.ReplaceAll(out, key, rep)
	}
	return out
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	return decodeJSONLimited(w, r, v, 4<<20)
}

// decodeJSONLimited is decodeJSON with a caller-chosen body cap and an opt-out
// from strict field checking. An import carries a whole ledger written by a
// possibly older or newer build, so unknown fields must be tolerated there; a
// form post must not be.
func decodeJSONLimited(w http.ResponseWriter, r *http.Request, v any, max int64) bool {
	return decodeBody(w, r, v, max, true)
}

// decodeLoose accepts unknown fields, for whole-document imports.
func decodeLoose(w http.ResponseWriter, r *http.Request, v any, max int64) bool {
	return decodeBody(w, r, v, max, false)
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any, max int64, strict bool) bool {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, max))
	if strict {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(v); err != nil {
		// DisallowUnknownFields makes the client's own extra fields fatal; that
		// is deliberate (it catches typos) but the message must name the cause.
		writeErr(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return false
	}
	return true
}

// errStatus maps a store error onto an HTTP status.
func errStatus(err error) (int, string) {
	if errors.Is(err, store.ErrNotFound) {
		return http.StatusNotFound, err.Error()
	}
	return http.StatusBadRequest, err.Error()
}

// ---------------------------------------------------------------------------
// Static assets
// ---------------------------------------------------------------------------

// handleStatic serves the SPA: real files from the embedded build, and
// index.html for every other path so client-side routing works on reload.
func (s *Server) handleStatic(w http.ResponseWriter, r *http.Request) {
	if s.assets == nil {
		http.Error(w, "web assets not built; run `bun run build` in web/", http.StatusServiceUnavailable)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	if path == "" {
		path = "index.html"
	}
	if f, err := s.assets.Open(path); err == nil {
		defer f.Close()
		if info, err := f.Stat(); err == nil && !info.IsDir() {
			// Fingerprinted asset names let the browser cache hard; the HTML
			// itself must always revalidate.
			if strings.HasPrefix(path, "assets/") {
				w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				w.Header().Set("Cache-Control", "no-cache")
			}
			http.ServeContent(w, r, path, info.ModTime(), f.(interface {
				Read([]byte) (int, error)
				Seek(int64, int) (int64, error)
			}))
			return
		}
	}
	index, err := fs.ReadFile(s.assets, "index.html")
	if err != nil {
		http.Error(w, "index.html missing from build", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(index)
}
