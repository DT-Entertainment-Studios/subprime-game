// Package auth resolves proxy accounts and stateless guest cookies (Spec.md §2).
package auth

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/DT-Entertainment-Studios/subprime-game/backend/internal/config"
)

type contextKey struct{}

const guestCookie = "subprime_guest"

// Signer authenticates guest credentials. Only the derived public ID goes into
// room state, presence or JSON, never the nonce or its signature.
type Signer struct{ key []byte }

func NewSigner(key string, log *slog.Logger) *Signer {
	if key != "" {
		return &Signer{key: []byte(key)}
	}
	log.Warn("COOKIE_SIGNING_KEY unset: temporary key invalidates guest cookies on restart")
	random := make([]byte, 32)
	rand.Read(random)
	return &Signer{key: random}
}

func (s *Signer) mac(purpose, payload string) string {
	h := hmac.New(sha256.New, s.key)
	h.Write([]byte(purpose + "\x00" + payload))
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Signer) issue() string {
	var nonce [32]byte
	rand.Read(nonce[:])
	payload := "v1." + hex.EncodeToString(nonce[:])
	return payload + "." + s.mac("subprime_guest", payload)
}

func (s *Signer) guestID(value string) string {
	const payloadLen = len("v1.") + 64
	if len(value) != payloadLen+1+64 || !strings.HasPrefix(value, "v1.") || value[payloadLen] != '.' {
		return ""
	}
	payload, sig := value[:payloadLen], value[payloadLen+1:]
	if _, err := hex.DecodeString(payload[3:]); err != nil {
		return ""
	}
	if !hmac.Equal([]byte(sig), []byte(s.mac("subprime_guest", payload))) {
		return ""
	}
	return "guest:" + s.mac("subprime_guest_public_id", payload)
}

func IsGuest(id string) bool { return strings.HasPrefix(id, "guest:") }

func accountID(raw string) string {
	if IsGuest(raw) || strings.HasPrefix(raw, "account:") {
		return "account:" + raw
	}
	return raw
}

// Identity is one resolved player identity.
type Identity struct {
	ID     string
	Name   string
	Email  string
	Groups []string
}

// User is a lazily provisioned in-memory user.
type User struct {
	Identity
	FirstSeen time.Time
}

// Store holds all users for the lifetime of the process.
type Store struct {
	mu    sync.Mutex
	users map[string]*User
	now   func() time.Time
}

// NewStore creates an empty user store.
func NewStore() *Store {
	return &Store{users: map[string]*User{}, now: time.Now}
}

// Upsert provisions a user on first sight and updates display data.
func (s *Store) Upsert(id Identity) *User {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id.ID]
	if !ok {
		u = &User{Identity: id, FirstSeen: s.now()}
		s.users[id.ID] = u
		return u
	}
	u.Identity = id
	return u
}

// Get returns a provisioned user.
func (s *Store) Get(id string) (*User, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, ok := s.users[id]
	return u, ok
}

// Middleware resolves once, including for the entire lifetime of an upgrade.
// A verified account takes precedence unless it would strand a live guest seat.
func Middleware(headers config.AuthHeaders, store *Store, signer *Signer,
	userRoom func(string) (string, bool)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := strings.TrimSpace(r.Header.Get(headers.User))
			var guest, value string
			if signer != nil {
				if cookie, err := r.Cookie(guestCookie); err == nil {
					value = cookie.Value
					guest = signer.guestID(value)
				}
				if guest != "" && id != "" {
					if _, seated := userRoom(guest); seated {
						id = ""
					}
				}
				if guest == "" && id == "" && r.Method == http.MethodGet && r.URL.Path == "/api/me" {
					value = signer.issue()
					guest = signer.guestID(value)
				}
			}
			var identity Identity
			switch {
			case id != "":
				name := strings.TrimSpace(r.Header.Get(headers.Name))
				if name == "" {
					name = id
				}
				identity = Identity{
					ID:     accountID(id),
					Name:   name,
					Email:  strings.TrimSpace(r.Header.Get(headers.Email)),
					Groups: splitGroups(r.Header.Get(headers.Groups)),
				}
				store.Upsert(identity)
			case guest != "":
				identity = Identity{ID: guest, Name: "Gast", Groups: []string{}}
				http.SetCookie(w, &http.Cookie{
					Name: guestCookie, Value: value, Path: "/", MaxAge: 400 * 24 * 60 * 60,
					Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
				})
			default:
				writeUnauthorized(w)
				return
			}
			ctx := context.WithValue(r.Context(), contextKey{}, identity)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func splitGroups(raw string) []string {
	fields := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		if field = strings.TrimSpace(field); field != "" {
			out = append(out, field)
		}
	}
	return out
}

// FromContext returns the identity stored by Middleware.
func FromContext(ctx context.Context) (Identity, bool) {
	id, ok := ctx.Value(contextKey{}).(Identity)
	return id, ok
}

func writeUnauthorized(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]string{
			"message": "Nicht angemeldet.",
			"code":    "unauthorized",
		},
	})
}
