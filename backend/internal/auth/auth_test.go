package auth

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestGuestCredentials(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	s := NewSigner("configured", logger)
	value := s.issue()
	id := s.guestID(value)
	if !IsGuest(id) || id != NewSigner("configured", logger).guestID(value) ||
		id == s.guestID(s.issue()) {
		t.Fatal("expected stable, distinct public IDs")
	}
	for _, part := range strings.Split(value, ".")[1:] {
		if strings.Contains(id, part) {
			t.Fatal("public ID reveals a credential")
		}
	}
	for _, invalid := range []string{
		"", id, value[1:], "v2" + value[2:], value + ".", value[:67] + "." + strings.Repeat("0", 64),
	} {
		if s.guestID(invalid) != "" {
			t.Fatal("invalid credential accepted")
		}
	}
	if NewSigner("other", logger).guestID(value) != "" || logs.Len() != 0 {
		t.Fatal("unexpected key acceptance or logging")
	}
	temporary := NewSigner("", logger)
	if temporary.guestID(temporary.issue()) == "" || !strings.Contains(logs.String(), "restart") ||
		strings.Count(logs.String(), "WARN") != 1 {
		t.Fatal("missing temporary key or warning")
	}
}

func TestAccountNamespace(t *testing.T) {
	for raw, want := range map[string]string{
		"bob": "bob", "guest:a": "account:guest:a", "account:guest:a": "account:account:guest:a",
	} {
		if got := accountID(raw); IsGuest(got) || got != want {
			t.Errorf("accountID(%q) = %q", raw, got)
		}
	}
}
