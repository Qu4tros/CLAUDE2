// Package deck holds the button layout model and the on-disk store for it
// and for paired devices.
package deck

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Action is what a button does when pressed. Only the fields of its Type are used.
type Action struct {
	Type   string `json:"type"`             // none|hotkey|media|text|open|command|page|macro|lock
	Keys   string `json:"keys,omitempty"`   // hotkey: "ctrl+shift+m"
	Key    string `json:"key,omitempty"`    // media: playpause|next|prev|stop|volup|voldown|mute
	Text   string `json:"text,omitempty"`   // text
	Enter  bool   `json:"enter,omitempty"`  // text: press Enter afterwards
	Target string `json:"target,omitempty"` // open: app, file, folder or URL
	Args   string `json:"args,omitempty"`   // open: optional arguments
	Cmd    string `json:"cmd,omitempty"`    // command
	Page   string `json:"page,omitempty"`   // page: page id, "back" or "home"
	Script string `json:"script,omitempty"` // macro
}

// Button is one key of the deck.
type Button struct {
	ID      string `json:"id"`
	Label   string `json:"label,omitempty"`
	Icon    string `json:"icon,omitempty"`
	Color   string `json:"color,omitempty"`
	Confirm bool   `json:"confirm,omitempty"`
	Action  Action `json:"action"`
}

// Page is an ordered list of buttons; nil entries are empty slots.
type Page struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Buttons []*Button `json:"buttons"`
}

// Deck is the whole layout. The first page is the home page.
type Deck struct {
	Rev   int64   `json:"rev"`
	Pages []*Page `json:"pages"`
}

// ActionTypes lists every action type the agent understands.
var ActionTypes = map[string]bool{
	"none": true, "hotkey": true, "media": true, "text": true, "open": true,
	"command": true, "page": true, "macro": true, "lock": true,
}

var (
	idRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	colorRe = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

const (
	maxPages   = 100
	maxButtons = 200
	maxField   = 10000
)

// Validate checks structure and limits, fills missing button IDs and trims
// trailing empty slots.
func (d *Deck) Validate() error {
	if d == nil || len(d.Pages) == 0 {
		return errors.New("en az bir sayfa olmalı")
	}
	if len(d.Pages) > maxPages {
		return fmt.Errorf("en fazla %d sayfa olabilir", maxPages)
	}
	pageIDs := map[string]bool{}
	for _, p := range d.Pages {
		if p == nil {
			return errors.New("boş sayfa kaydı")
		}
		if !idRe.MatchString(p.ID) || pageIDs[p.ID] {
			return fmt.Errorf("geçersiz ya da tekrarlanan sayfa kimliği: %q", p.ID)
		}
		pageIDs[p.ID] = true
		p.Name = strings.TrimSpace(p.Name)
		if p.Name == "" {
			p.Name = "Sayfa"
		}
		if utf8.RuneCountInString(p.Name) > 40 {
			return fmt.Errorf("sayfa adı çok uzun: %q", p.Name)
		}
		if len(p.Buttons) > maxButtons {
			return fmt.Errorf("%q sayfasında en fazla %d buton olabilir", p.Name, maxButtons)
		}
		btnIDs := map[string]bool{}
		for _, b := range p.Buttons {
			if b == nil {
				continue
			}
			if b.ID == "" {
				b.ID = NewID()
			}
			if !idRe.MatchString(b.ID) || btnIDs[b.ID] {
				return fmt.Errorf("%q sayfasında geçersiz ya da tekrarlanan buton kimliği: %q", p.Name, b.ID)
			}
			btnIDs[b.ID] = true
			if err := b.validate(); err != nil {
				return fmt.Errorf("%q butonu: %w", b.title(), err)
			}
		}
		for len(p.Buttons) > 0 && p.Buttons[len(p.Buttons)-1] == nil {
			p.Buttons = p.Buttons[:len(p.Buttons)-1]
		}
		if p.Buttons == nil {
			p.Buttons = []*Button{}
		}
	}
	return nil
}

func (b *Button) title() string {
	if b.Label != "" {
		return b.Label
	}
	if b.Icon != "" {
		return b.Icon
	}
	return b.ID
}

func (b *Button) validate() error {
	switch {
	case utf8.RuneCountInString(b.Label) > 60:
		return errors.New("etiket en fazla 60 karakter olabilir")
	case len(b.Icon) > 64:
		return errors.New("simge çok uzun")
	case b.Color != "" && !colorRe.MatchString(b.Color):
		return fmt.Errorf("geçersiz renk: %q", b.Color)
	case !ActionTypes[b.Action.Type]:
		return fmt.Errorf("bilinmeyen eylem türü: %q", b.Action.Type)
	}
	a := b.Action
	for _, f := range []string{a.Keys, a.Key, a.Text, a.Target, a.Args, a.Cmd, a.Page, a.Script} {
		if len(f) > maxField {
			return errors.New("eylem alanı çok uzun")
		}
	}
	return nil
}

// Clone returns a deep copy.
func (d *Deck) Clone() *Deck {
	b, _ := json.Marshal(d)
	var c Deck
	_ = json.Unmarshal(b, &c)
	return &c
}

// Button finds a button by page and button ID.
func (d *Deck) Button(pageID, buttonID string) *Button {
	for _, p := range d.Pages {
		if p.ID != pageID {
			continue
		}
		for _, b := range p.Buttons {
			if b != nil && b.ID == buttonID {
				return b
			}
		}
	}
	return nil
}

// NewID returns a short random identifier.
func NewID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Device is a paired phone or tablet. Only a hash of its token is stored.
type Device struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	TokenHash string    `json:"tokenHash,omitempty"`
	Created   time.Time `json:"created"`
	LastSeen  time.Time `json:"lastSeen"`
}

type fileData struct {
	Version int       `json:"version"`
	Deck    *Deck     `json:"deck"`
	Devices []*Device `json:"devices"`
}

// Store keeps the deck and devices in memory and persists them as JSON.
type Store struct {
	mu   sync.Mutex
	path string
	data fileData
}

// Open loads the store at path, creating it with the default deck for goos
// when missing. A corrupt file is moved aside and reported in warning.
func Open(path, goos string) (s *Store, warning string, err error) {
	s = &Store{path: path}
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		s.data = fileData{Version: 1, Deck: Default(goos)}
		return s, "", s.saveLocked()
	}
	if err != nil {
		return nil, "", err
	}
	var fd fileData
	if err := json.Unmarshal(raw, &fd); err != nil || fd.Deck.Validate() != nil {
		bad := path + ".bozuk-" + time.Now().Format("20060102-150405")
		_ = os.Rename(path, bad)
		s.data = fileData{Version: 1, Deck: Default(goos), Devices: fd.Devices}
		warning = "ayar dosyası okunamadı; varsayılan düzen yüklendi (eski dosya: " + bad + ")"
		return s, warning, s.saveLocked()
	}
	fd.Version = 1
	s.data = fd
	return s, "", nil
}

// Path returns the file the store writes to.
func (s *Store) Path() string { return s.path }

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.data, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// Deck returns a copy of the current deck.
func (s *Store) Deck() *Deck {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.data.Deck.Clone()
}

// SetDeck validates and stores d, bumping its revision; it returns a copy.
func (s *Store) SetDeck(d *Deck) (*Deck, error) {
	d = d.Clone()
	if err := d.Validate(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d.Rev = s.data.Deck.Rev + 1
	old := s.data.Deck
	s.data.Deck = d
	if err := s.saveLocked(); err != nil {
		s.data.Deck = old
		return nil, fmt.Errorf("kaydedilemedi: %w", err)
	}
	return d.Clone(), nil
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// AddDevice pairs a new device and returns it with its secret token.
func (s *Store) AddDevice(name string) (Device, string, error) {
	tb := make([]byte, 32)
	if _, err := rand.Read(tb); err != nil {
		return Device{}, "", err
	}
	token := hex.EncodeToString(tb)
	now := time.Now().UTC().Truncate(time.Second)
	d := &Device{ID: NewID(), Name: name, TokenHash: hashToken(token), Created: now, LastSeen: now}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data.Devices = append(s.data.Devices, d)
	if err := s.saveLocked(); err != nil {
		s.data.Devices = s.data.Devices[:len(s.data.Devices)-1]
		return Device{}, "", err
	}
	out := *d
	out.TokenHash = ""
	return out, token, nil
}

// DeviceByToken finds the device a token belongs to.
func (s *Store) DeviceByToken(token string) (Device, bool) {
	if token == "" {
		return Device{}, false
	}
	h := []byte(hashToken(token))
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.data.Devices {
		if subtle.ConstantTimeCompare(h, []byte(d.TokenHash)) == 1 {
			out := *d
			out.TokenHash = ""
			return out, true
		}
	}
	return Device{}, false
}

// Touch records that a device was seen; it writes at most every 10 minutes.
func (s *Store) Touch(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.data.Devices {
		if d.ID == id && time.Since(d.LastSeen) > 10*time.Minute {
			d.LastSeen = time.Now().UTC().Truncate(time.Second)
			_ = s.saveLocked()
		}
	}
}

// RemoveDevice unpairs a device.
func (s *Store) RemoveDevice(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, d := range s.data.Devices {
		if d.ID == id {
			s.data.Devices = append(s.data.Devices[:i], s.data.Devices[i+1:]...)
			_ = s.saveLocked()
			return true
		}
	}
	return false
}

// Devices lists paired devices without their token hashes.
func (s *Store) Devices() []Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Device, 0, len(s.data.Devices))
	for _, d := range s.data.Devices {
		c := *d
		c.TokenHash = ""
		out = append(out, c)
	}
	return out
}
