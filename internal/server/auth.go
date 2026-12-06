package server

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"math/big"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	maxPINFails = 5
	pinLockout  = 30 * time.Second
)

// pinGate holds the pairing PIN and throttles guessing: after maxPINFails
// wrong tries the PIN changes and pairing pauses for pinLockout.
type pinGate struct {
	mu          sync.Mutex
	pin         string
	fails       int
	lockedUntil time.Time
}

func newPIN() string {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%06d", n.Int64())
}

func newPINGate() *pinGate { return &pinGate{pin: newPIN()} }

func (g *pinGate) Get() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.pin
}

func (g *pinGate) Rotate() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pin, g.fails = newPIN(), 0
	return g.pin
}

// Check tests a PIN. wait > 0 means pairing is paused; rotated reports that
// this attempt used up the allowed failures and the PIN was replaced.
func (g *pinGate) Check(pin string, now time.Time) (ok bool, wait time.Duration, rotated bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if now.Before(g.lockedUntil) {
		return false, g.lockedUntil.Sub(now), false
	}
	if len(pin) == len(g.pin) && subtle.ConstantTimeCompare([]byte(pin), []byte(g.pin)) == 1 {
		g.fails = 0
		return true, 0, false
	}
	g.fails++
	if g.fails >= maxPINFails {
		g.pin, g.fails = newPIN(), 0
		g.lockedUntil = now.Add(pinLockout)
		return false, pinLockout, true
	}
	return false, 0, false
}

// allowedHost accepts IP literals, localhost, *.local and this computer's
// name; anything else may be a DNS-rebinding attempt.
func allowedHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "" {
		return false
	}
	if host == "localhost" || net.ParseIP(host) != nil || strings.HasSuffix(host, ".local") {
		return true
	}
	name, _ := os.Hostname()
	return name != "" && strings.EqualFold(host, name)
}

func isLoopbackHost(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// isLocal reports a browser on this computer, which may edit without pairing.
func (s *Server) isLocal(r *http.Request) bool {
	if !s.opt.TrustLoopback {
		return false
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(ip).IsLoopback() {
		return false
	}
	return isLoopbackHost(r.Host)
}

// sameOrigin rejects cross-site browser requests.
func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && strings.EqualFold(u.Host, r.Host)
}

func (s *Server) localOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isLocal(r) || !sameOrigin(r) {
			jsonError(w, http.StatusForbidden, "yalnızca bu bilgisayardan erişilebilir")
			return
		}
		h(w, r)
	}
}

func cleanName(name string) string {
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(name))
	if r := []rune(name); len(r) > 40 {
		name = string(r[:40])
	}
	if name == "" {
		name = "Cihaz"
	}
	return name
}

func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	// A JSON body forces a CORS preflight, so other websites cannot post here.
	if mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mt != "application/json" || !sameOrigin(r) {
		jsonError(w, http.StatusUnsupportedMediaType, "geçersiz istek")
		return
	}
	var req struct {
		PIN  string `json:"pin"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		jsonError(w, http.StatusBadRequest, "geçersiz istek")
		return
	}
	ok, wait, rotated := s.pin.Check(strings.TrimSpace(req.PIN), time.Now())
	if rotated {
		s.opt.Logf("Çok fazla hatalı PIN denemesi; PIN değişti. Yeni PIN: %s", s.pin.Get())
		s.hub.broadcastLocal(map[string]string{"t": "devices"})
	}
	if wait > 0 {
		jsonError(w, http.StatusTooManyRequests, fmt.Sprintf("Çok fazla deneme. %d saniye sonra yeniden deneyin.", int(wait.Seconds()+0.99)))
		return
	}
	if !ok {
		jsonError(w, http.StatusUnauthorized, "PIN hatalı")
		return
	}
	dev, token, err := s.opt.Store.AddDevice(cleanName(req.Name))
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "cihaz kaydedilemedi")
		return
	}
	s.opt.Logf("Yeni cihaz eşleşti: %s", dev.Name)
	s.hub.broadcastLocal(map[string]string{"t": "devices", "added": dev.Name})
	writeJSON(w, http.StatusOK, map[string]any{"token": token, "device": map[string]string{"id": dev.ID, "name": dev.Name}})
}

func (s *Server) pairURLs() []string {
	pin := s.pin.Get()
	var out []string
	for _, ip := range LANIPs() {
		out = append(out, fmt.Sprintf("http://%s/?pin=%s", net.JoinHostPort(ip, fmt.Sprint(s.opt.Port)), pin))
	}
	return out
}

func (s *Server) localInfo(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"pin":     s.pin.Get(),
		"urls":    s.pairURLs(),
		"devices": s.opt.Store.Devices(),
		"server":  s.serverInfo(),
		"config":  s.opt.Store.Path(),
	})
}

func (s *Server) rotatePIN(w http.ResponseWriter, _ *http.Request) {
	pin := s.pin.Rotate()
	s.opt.Logf("Yeni PIN: %s", pin)
	writeJSON(w, http.StatusOK, map[string]string{"pin": pin})
}

func (s *Server) removeDevice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !s.opt.Store.RemoveDevice(id) {
		jsonError(w, http.StatusNotFound, "cihaz bulunamadı")
		return
	}
	s.hub.kick(id)
	s.opt.Logf("Cihazın eşleşmesi kaldırıldı (%s)", id)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) qrSVG(w http.ResponseWriter, r *http.Request) {
	u := r.URL.Query().Get("u")
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		jsonError(w, http.StatusBadRequest, "geçersiz adres")
		return
	}
	svg, err := QRSVG(u)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(svg))
}
