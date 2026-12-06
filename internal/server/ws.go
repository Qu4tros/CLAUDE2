package server

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"streamdesk/internal/actions"
	"streamdesk/internal/deck"
)

// WebSocket close codes the web app understands.
const (
	closeUnauthorized = 4001
	closeRevoked      = 4003
)

type inMsg struct {
	T      string       `json:"t"`
	Token  string       `json:"token,omitempty"`
	Rid    int64        `json:"rid,omitempty"`
	Page   string       `json:"page,omitempty"`
	ID     string       `json:"id,omitempty"`
	Action *deck.Action `json:"action,omitempty"`
	Deck   *deck.Deck   `json:"deck,omitempty"`
}

type reply struct {
	T   string `json:"t"`
	Rid int64  `json:"rid"`
	OK  bool   `json:"ok"`
	Msg string `json:"msg,omitempty"`
	Rev int64  `json:"rev,omitempty"`
}

type client struct {
	c     *websocket.Conn
	local bool
	dev   deck.Device
}

func (cl *client) name() string {
	if cl.dev.Name != "" {
		return cl.dev.Name
	}
	return "Bu bilgisayar"
}

func (cl *client) send(v any) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = wsjson.Write(ctx, cl.c, v)
}

type hub struct {
	mu      sync.Mutex
	clients map[*client]bool
}

func newHub() *hub { return &hub{clients: map[*client]bool{}} }

func (h *hub) add(cl *client)    { h.mu.Lock(); h.clients[cl] = true; h.mu.Unlock() }
func (h *hub) remove(cl *client) { h.mu.Lock(); delete(h.clients, cl); h.mu.Unlock() }

func (h *hub) each(f func(*client)) {
	h.mu.Lock()
	list := make([]*client, 0, len(h.clients))
	for cl := range h.clients {
		list = append(list, cl)
	}
	h.mu.Unlock()
	for _, cl := range list {
		f(cl)
	}
}

func (h *hub) broadcast(v any) { h.each(func(cl *client) { go cl.send(v) }) }

func (h *hub) broadcastLocal(v any) {
	h.each(func(cl *client) {
		if cl.local {
			go cl.send(v)
		}
	})
}

// kick disconnects every connection of an unpaired device.
func (h *hub) kick(deviceID string) {
	h.each(func(cl *client) {
		if cl.dev.ID == deviceID && !cl.local {
			// Close waits for the phone's reply; do not block the caller on it.
			go cl.c.Close(closeRevoked, "eşleşme kaldırıldı")
		}
	})
}

func (s *Server) serveWS(w http.ResponseWriter, r *http.Request) {
	// Accept rejects cross-origin browser connections by default.
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		s.opt.Logf("Bağlantı reddedildi (%s): %v", r.RemoteAddr, err)
		return
	}
	defer c.CloseNow()
	c.SetReadLimit(4 << 20)
	ctx := r.Context()

	var hello inMsg
	hctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	err = wsjson.Read(hctx, c, &hello)
	cancel()
	if err != nil || hello.T != "hello" {
		_ = c.Close(websocket.StatusPolicyViolation, "hello bekleniyordu")
		return
	}
	cl := &client{c: c, local: s.isLocal(r)}
	if dev, ok := s.opt.Store.DeviceByToken(hello.Token); ok {
		cl.dev = dev
		s.opt.Store.Touch(dev.ID)
	} else if !cl.local {
		_ = c.Close(closeUnauthorized, "eşleşme gerekli")
		return
	}
	s.hub.add(cl)
	defer s.hub.remove(cl)
	cl.send(map[string]any{
		"t": "welcome", "deck": s.opt.Store.Deck(), "local": cl.local,
		"device": map[string]string{"id": cl.dev.ID, "name": cl.dev.Name}, "server": s.serverInfo(),
	})
	for {
		var m inMsg
		rctx, cancel := context.WithTimeout(ctx, 75*time.Second) // clients ping every 20 s
		err := wsjson.Read(rctx, c, &m)
		cancel()
		if err != nil {
			return
		}
		s.handle(cl, &m)
	}
}

func (s *Server) handle(cl *client, m *inMsg) {
	switch m.T {
	case "ping":
		cl.send(map[string]string{"t": "pong"})
	case "press":
		b := s.opt.Store.Deck().Button(m.Page, m.ID)
		if b == nil {
			cl.send(reply{T: "ack", Rid: m.Rid, Msg: "Buton bulunamadı; sayfa yenileniyor"})
			cl.send(map[string]any{"t": "deck", "deck": s.opt.Store.Deck()})
			return
		}
		label := b.Label
		if label == "" {
			label = b.Icon
		}
		go s.run(cl, m.Rid, b.Action, label)
	case "test":
		if m.Action == nil {
			cl.send(reply{T: "ack", Rid: m.Rid, Msg: "eylem eksik"})
			return
		}
		go s.run(cl, m.Rid, *m.Action, "deneme")
	case "save":
		if m.Deck == nil {
			cl.send(reply{T: "saved", Rid: m.Rid, Msg: "düzen eksik"})
			return
		}
		for _, p := range m.Deck.Pages {
			if p == nil {
				continue
			}
			for _, b := range p.Buttons {
				if b == nil {
					continue
				}
				if err := actions.Check(b.Action); err != nil {
					cl.send(reply{T: "saved", Rid: m.Rid, Msg: fmt.Sprintf("%q: %v", b.Label, err)})
					return
				}
			}
		}
		d, err := s.opt.Store.SetDeck(m.Deck)
		if err != nil {
			cl.send(reply{T: "saved", Rid: m.Rid, Msg: err.Error()})
			return
		}
		cl.send(reply{T: "saved", Rid: m.Rid, OK: true, Rev: d.Rev})
		s.hub.broadcast(map[string]any{"t": "deck", "deck": d})
	}
}

func (s *Server) run(cl *client, rid int64, a deck.Action, label string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	msg, err := s.opt.Runner.Run(ctx, a)
	if err != nil {
		s.opt.Logf("✗ %s → %s: %v", cl.name(), label, err)
		cl.send(reply{T: "ack", Rid: rid, Msg: err.Error()})
		return
	}
	s.opt.Logf("✓ %s → %s", cl.name(), label)
	cl.send(reply{T: "ack", Rid: rid, OK: true, Msg: msg})
}
