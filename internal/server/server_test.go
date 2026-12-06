package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"streamdesk/internal/actions"
	"streamdesk/internal/deck"
	"streamdesk/internal/input"
)

type env struct {
	srv   *Server
	ts    *httptest.Server
	store *deck.Store
	drv   *input.DryRun
}

func newEnv(t *testing.T, trustLoopback bool) *env {
	t.Helper()
	store, _, err := deck.Open(filepath.Join(t.TempDir(), "config.json"), "windows")
	if err != nil {
		t.Fatal(err)
	}
	drv := &input.DryRun{}
	web := fstest.MapFS{"index.html": {Data: []byte("<!doctype html>ok")}, "app.js": {Data: []byte("1")}}
	srv := New(Options{Port: 8765, Version: "test", Store: store, Runner: actions.NewRunner(drv), Web: web, TrustLoopback: trustLoopback})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &env{srv: srv, ts: ts, store: store, drv: drv}
}

func postJSON(t *testing.T, url, body string) (*http.Response, map[string]any) {
	t.Helper()
	resp, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var m map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&m)
	return resp, m
}

func TestStaticAndHostGuard(t *testing.T) {
	e := newEnv(t, true)
	resp, err := http.Get(e.ts.URL + "/")
	if err != nil || resp.StatusCode != 200 || resp.Header.Get("Content-Security-Policy") == "" {
		t.Fatalf("index: %v %v", err, resp)
	}
	etag := resp.Header.Get("ETag")
	req, _ := http.NewRequest("GET", e.ts.URL+"/", nil)
	req.Header.Set("If-None-Match", etag)
	if r, _ := http.DefaultClient.Do(req); r.StatusCode != http.StatusNotModified {
		t.Errorf("want 304, got %d", r.StatusCode)
	}
	if r, _ := http.Get(e.ts.URL + "/app.js"); !strings.HasPrefix(r.Header.Get("Content-Type"), "text/javascript") {
		t.Errorf("js content type %q", r.Header.Get("Content-Type"))
	}
	req, _ = http.NewRequest("GET", e.ts.URL+"/api/health", nil)
	req.Host = "evil.example.com"
	if r, _ := http.DefaultClient.Do(req); r.StatusCode != http.StatusForbidden {
		t.Errorf("foreign Host header allowed: %d", r.StatusCode)
	}
	if r, _ := http.Get(e.ts.URL + "/nope"); r.StatusCode != 404 {
		t.Errorf("want 404, got %d", r.StatusCode)
	}
}

func TestPairingAndLockout(t *testing.T) {
	e := newEnv(t, false)
	// Wrong content type is refused (CSRF protection).
	resp, err := http.Post(e.ts.URL+"/api/pair", "text/plain", strings.NewReader(`{"pin":"1"}`))
	if err != nil || resp.StatusCode != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain pairing: %v %v", err, resp.StatusCode)
	}
	pin := e.srv.PIN()
	resp, m := postJSON(t, e.ts.URL+"/api/pair", `{"pin":"`+pin+`","name":"Telefonum\u0007"}`)
	if resp.StatusCode != 200 || m["token"] == "" {
		t.Fatalf("pairing failed: %d %v", resp.StatusCode, m)
	}
	if devs := e.store.Devices(); len(devs) != 1 || devs[0].Name != "Telefonum" {
		t.Fatalf("device not stored cleanly: %+v", devs)
	}
	wrong := "000000"
	if pin == wrong {
		wrong = "111111"
	}
	for i := 1; i < maxPINFails; i++ {
		if r, _ := postJSON(t, e.ts.URL+"/api/pair", `{"pin":"`+wrong+`"}`); r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: want 401, got %d", i, r.StatusCode)
		}
	}
	if r, _ := postJSON(t, e.ts.URL+"/api/pair", `{"pin":"`+wrong+`"}`); r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("want lockout, got %d", r.StatusCode)
	}
	if e.srv.PIN() == pin {
		t.Error("PIN should change after too many failures")
	}
	if r, _ := postJSON(t, e.ts.URL+"/api/pair", `{"pin":"`+e.srv.PIN()+`"}`); r.StatusCode != http.StatusTooManyRequests {
		t.Error("even the right PIN must wait during the lockout")
	}
}

func TestLocalOnlyEndpoints(t *testing.T) {
	remote := newEnv(t, false)
	for _, p := range []string{"/api/local", "/api/qr.svg?u=http://x"} {
		if r, _ := http.Get(remote.ts.URL + p); r.StatusCode != http.StatusForbidden {
			t.Errorf("%s reachable from another device: %d", p, r.StatusCode)
		}
	}
	local := newEnv(t, true)
	r, err := http.Get(local.ts.URL + "/api/local")
	if err != nil || r.StatusCode != 200 {
		t.Fatalf("local info: %v %d", err, r.StatusCode)
	}
	var info struct {
		PIN  string   `json:"pin"`
		URLs []string `json:"urls"`
	}
	_ = json.NewDecoder(r.Body).Decode(&info)
	if info.PIN != local.srv.PIN() || len(info.URLs) == 0 || !strings.Contains(info.URLs[0], "?pin="+info.PIN) {
		t.Errorf("bad local info: %+v", info)
	}
	r, _ = http.Get(local.ts.URL + "/api/qr.svg?u=" + info.URLs[0])
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "image/svg+xml" {
		t.Errorf("qr: %d %s", r.StatusCode, r.Header.Get("Content-Type"))
	}
	req, _ := http.NewRequest("POST", local.ts.URL+"/api/pin", nil)
	req.Header.Set("Origin", "http://evil.example.com")
	if r, _ := http.DefaultClient.Do(req); r.StatusCode != http.StatusForbidden {
		t.Errorf("cross-origin PIN rotation allowed: %d", r.StatusCode)
	}
}

func dial(t *testing.T, e *env) *websocket.Conn {
	t.Helper()
	c, _, err := websocket.Dial(context.Background(), "ws"+strings.TrimPrefix(e.ts.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.CloseNow() })
	return c
}

func read(t *testing.T, c *websocket.Conn) map[string]any {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var m map[string]any
	if err := wsjson.Read(ctx, c, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func send(t *testing.T, c *websocket.Conn, v any) {
	t.Helper()
	if err := wsjson.Write(context.Background(), c, v); err != nil {
		t.Fatal(err)
	}
}

func TestWebSocketFlow(t *testing.T) {
	e := newEnv(t, false)

	// Unpaired devices are refused.
	c := dial(t, e)
	send(t, c, map[string]string{"t": "hello", "token": "nope"})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var m map[string]any
	if err := wsjson.Read(ctx, c, &m); websocket.CloseStatus(err) != closeUnauthorized {
		t.Fatalf("want close %d, got %v", closeUnauthorized, err)
	}

	_, token, _ := e.store.AddDevice("Telefon")
	phone := dial(t, e)
	send(t, phone, map[string]string{"t": "hello", "token": token})
	w := read(t, phone)
	if w["t"] != "welcome" || w["local"] != false {
		t.Fatalf("welcome: %v", w)
	}
	d := e.store.Deck()
	first := d.Pages[0].Buttons[0] // media playpause
	send(t, phone, map[string]any{"t": "press", "rid": 7, "page": "home", "id": first.ID})
	if ack := read(t, phone); ack["t"] != "ack" || ack["rid"] != 7.0 || ack["ok"] != true {
		t.Fatalf("ack: %v", ack)
	}
	if calls := e.drv.Calls(); len(calls) != 1 || calls[0] != "medya playpause" {
		t.Fatalf("driver calls: %v", calls)
	}
	send(t, phone, map[string]any{"t": "test", "rid": 8, "action": map[string]string{"type": "hotkey", "keys": "nope+x"}})
	if ack := read(t, phone); ack["ok"] != false || ack["msg"] == "" {
		t.Fatalf("bad hotkey should fail: %v", ack)
	}

	// Saving reaches every connected device.
	tablet := dial(t, e)
	_, token2, _ := e.store.AddDevice("Tablet")
	send(t, tablet, map[string]string{"t": "hello", "token": token2})
	read(t, tablet)
	d.Pages[0].Name = "Yayın"
	send(t, phone, map[string]any{"t": "save", "rid": 9, "deck": d})
	gotSaved, gotDeck := false, false
	for i := 0; i < 2; i++ {
		msg := read(t, phone)
		gotSaved = gotSaved || (msg["t"] == "saved" && msg["ok"] == true)
		gotDeck = gotDeck || msg["t"] == "deck"
	}
	if !gotSaved || !gotDeck {
		t.Fatal("phone did not get saved+deck")
	}
	if msg := read(t, tablet); msg["t"] != "deck" {
		t.Fatalf("tablet did not get the new deck: %v", msg)
	}
	if e.store.Deck().Pages[0].Name != "Yayın" {
		t.Error("deck not stored")
	}
	d.Pages[0].Buttons[0].Action = deck.Action{Type: "hotkey", Keys: "ctrl+nope"}
	send(t, phone, map[string]any{"t": "save", "rid": 10, "deck": d})
	if msg := read(t, phone); msg["t"] != "saved" || msg["ok"] != false {
		t.Fatalf("invalid deck accepted: %v", msg)
	}

	// Unpairing disconnects the device.
	for _, dev := range e.store.Devices() {
		if dev.Name == "Tablet" {
			e.store.RemoveDevice(dev.ID)
			e.srv.hub.kick(dev.ID)
		}
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel2()
	if err := wsjson.Read(ctx2, tablet, &m); websocket.CloseStatus(err) != closeRevoked {
		t.Fatalf("want close %d, got %v", closeRevoked, err)
	}
}

func TestLocalBrowserNeedsNoToken(t *testing.T) {
	e := newEnv(t, true)
	c := dial(t, e)
	send(t, c, map[string]string{"t": "hello"})
	if w := read(t, c); w["t"] != "welcome" || w["local"] != true {
		t.Fatalf("local welcome: %v", w)
	}
}

func TestQRSVG(t *testing.T) {
	svg, err := QRSVG("http://192.168.1.2:8765/?pin=123456")
	if err != nil || !strings.HasPrefix(svg, "<svg") || !strings.Contains(svg, "h1v1h-1z") {
		t.Fatalf("QRSVG: %v %.60s", err, svg)
	}
}

func TestAllowedHost(t *testing.T) {
	for h, want := range map[string]bool{
		"localhost:8765": true, "127.0.0.1:8765": true, "192.168.1.5:8765": true, "[::1]:8765": true,
		"masaustu.local:8765": true, "evil.com": false, "": false, "192.168.1.5.nip.io:8765": false,
	} {
		if got := allowedHost(h); got != want {
			t.Errorf("allowedHost(%q) = %v, want %v", h, got, want)
		}
	}
}
