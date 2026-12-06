// Package server serves the web app and the WebSocket API phones use.
package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path"
	"runtime"
	"strings"

	"streamdesk/internal/actions"
	"streamdesk/internal/deck"
)

// Options configures a Server.
type Options struct {
	Port    int
	Version string
	Store   *deck.Store
	Runner  *actions.Runner
	Web     fs.FS
	Logf    func(format string, args ...any)
	// TrustLoopback lets browsers on this computer in without pairing.
	TrustLoopback bool
}

// Server is the HTTP + WebSocket server.
type Server struct {
	opt    Options
	pin    *pinGate
	hub    *hub
	files  map[string]staticFile
	host   string
	osName string
}

type staticFile struct {
	body  []byte
	etag  string
	ctype string
}

// New builds a server; it panics only if the embedded web files are unreadable.
func New(opt Options) *Server {
	if opt.Logf == nil {
		opt.Logf = func(string, ...any) {}
	}
	host, _ := os.Hostname()
	s := &Server{opt: opt, pin: newPINGate(), hub: newHub(), files: map[string]staticFile{}, host: host, osName: runtime.GOOS}
	err := fs.WalkDir(opt.Web, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasSuffix(p, ".go") {
			return err
		}
		b, err := fs.ReadFile(opt.Web, p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		ct := mime.TypeByExtension(path.Ext(p))
		switch path.Ext(p) {
		case ".webmanifest":
			ct = "application/manifest+json"
		case ".js":
			ct = "text/javascript; charset=utf-8"
		}
		s.files["/"+p] = staticFile{body: b, etag: `"` + hex.EncodeToString(sum[:8]) + `"`, ctype: ct}
		return nil
	})
	if err != nil {
		panic(err)
	}
	return s
}

// PIN returns the current pairing PIN.
func (s *Server) PIN() string { return s.pin.Get() }

// Handler returns the root HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("POST /api/pair", s.pair)
	mux.HandleFunc("GET /api/local", s.localOnly(s.localInfo))
	mux.HandleFunc("GET /api/qr.svg", s.localOnly(s.qrSVG))
	mux.HandleFunc("POST /api/pin", s.localOnly(s.rotatePIN))
	mux.HandleFunc("DELETE /api/devices/{id}", s.localOnly(s.removeDevice))
	mux.HandleFunc("GET /ws", s.serveWS)
	mux.HandleFunc("GET /", s.static)
	return s.guard(mux)
}

const csp = "default-src 'self'; img-src 'self' data: blob:; media-src 'self' data: blob:; " +
	"style-src 'self' 'unsafe-inline'; connect-src 'self' ws: wss:; frame-ancestors 'none'; base-uri 'none'"

// guard rejects unexpected Host headers (DNS rebinding) and sets security headers.
func (s *Server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowedHost(r.Host) {
			s.opt.Logf("İzin verilmeyen adres reddedildi: %q", r.Host)
			http.Error(w, "izin verilmeyen adres", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", csp)
		next.ServeHTTP(w, r)
	})
}

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if p == "/" {
		p = "/index.html"
	}
	f, ok := s.files[p]
	if !ok {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Cache-Control", "no-cache")
	h.Set("ETag", f.etag)
	if r.Header.Get("If-None-Match") == f.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	if f.ctype != "" {
		h.Set("Content-Type", f.ctype)
	}
	_, _ = w.Write(f.body)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func jsonError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"app": "streamdesk", "version": s.opt.Version})
}

func (s *Server) serverInfo() map[string]any {
	return map[string]any{"name": s.host, "os": s.osName, "version": s.opt.Version}
}
