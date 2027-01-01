package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func envFrom(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestDefaults(t *testing.T) {
	cfg, err := Load(envFrom(nil))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "auth user header", got: cfg.Auth.User, want: "X-Forwarded-User"},
		{name: "auth name header", got: cfg.Auth.Name, want: "X-Forwarded-Preferred-Username"},
		{name: "auth email header", got: cfg.Auth.Email, want: "X-Forwarded-Email"},
		{name: "auth groups header", got: cfg.Auth.Groups, want: "X-Forwarded-Groups"},
		{name: "log level", got: cfg.LogLevel, want: "info"},
		{name: "static dir", got: cfg.StaticDir, want: ""},
		{name: "guest mode", got: cfg.GuestMode, want: "joining"},
		{name: "login URL", got: cfg.LoginURL, want: ""},
		{name: "logout URL", got: cfg.LogoutURL, want: ""},
	}
	for _, tc := range tests {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}
	if cfg.Port != 8080 {
		t.Errorf("port = %d, want 8080", cfg.Port)
	}
}

func TestAuthURLs(t *testing.T) {
	const login = "https://auth.###TOPLEVEL_DOMAIN###/auth-proxy/start?prompt=select_account"
	const logout = "http://localhost:4180/sign_out"
	for _, pair := range [][2]string{{login, logout}, {login, ""}, {"", logout}} {
		cfg, err := Load(envFrom(map[string]string{
			"LOGIN_URL": " " + pair[0] + " ", "LOGOUT_URL": " " + pair[1] + " ",
		}))
		if err != nil || cfg.LoginURL != pair[0] || cfg.LogoutURL != pair[1] {
			t.Errorf("Load() did not preserve independent overrides: %v", err)
		}
	}
	for _, bad := range []string{
		"/login", "//proxy/start", "ftp://proxy", "http://:4180/start", "https://proxy:70000",
		"https://user:secret@proxy/start", "https://proxy/start#fragment", "https://proxy/start#",
		"https://auth.###BAD###/start", "https://proxy/###TOPLEVEL_DOMAIN###", "https://proxy/a b",
	} {
		_, err := Load(envFrom(map[string]string{"LOGIN_URL": bad, "LOGOUT_URL": bad}))
		if err == nil || !strings.Contains(err.Error(), "LOGIN_URL") ||
			!strings.Contains(err.Error(), "LOGOUT_URL") || strings.Contains(err.Error(), bad) ||
			strings.Contains(err.Error(), "secret") {
			t.Errorf("expected both URL errors without values, got %v", err)
		}
	}
}

func TestGuestConfig(t *testing.T) {
	for input, want := range map[string]string{
		" ": "joining", " joining ": "joining", "full": "full", "disabled": "disabled",
	} {
		cfg, err := Load(envFrom(map[string]string{"GUEST_MODE": input, "COOKIE_SIGNING_KEY": " test "}))
		if err != nil || cfg.GuestMode != want || cfg.CookieSigningKey != "test" {
			t.Errorf("guest config for %q: mode=%q err=%v", input, cfg.GuestMode, err)
		}
	}
}

func TestTrimming(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{
		"PORT":             " 9090 ",
		"LOG_LEVEL":        " DEBUG ",
		"AUTH_HEADER_USER": " X-User ",
	}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != 9090 || cfg.LogLevel != "debug" || cfg.Auth.User != "X-User" {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestInvalidValues(t *testing.T) {
	tests := []struct {
		name   string
		values map[string]string
	}{
		{name: "port not a number", values: map[string]string{"PORT": "abc"}},
		{name: "port out of range", values: map[string]string{"PORT": "70000"}},
		{name: "unknown log level", values: map[string]string{"LOG_LEVEL": "trace"}},
		{name: "unknown guest mode", values: map[string]string{"GUEST_MODE": "true"}},
		{name: "static dir missing", values: map[string]string{"STATIC_DIR": "/does/not/exist"}},
		{name: "header with whitespace", values: map[string]string{"AUTH_HEADER_USER": "X User"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Load(envFrom(tc.values)); err == nil {
				t.Errorf("Load() = nil, want error")
			}
		})
	}
}

func TestStaticDirExists(t *testing.T) {
	dir := t.TempDir()
	cfg, err := Load(envFrom(map[string]string{"STATIC_DIR": dir}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.StaticDir != dir {
		t.Errorf("static dir = %q, want %q", cfg.StaticDir, dir)
	}
	file := filepath.Join(dir, "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if _, err := Load(envFrom(map[string]string{"STATIC_DIR": file})); err == nil {
		t.Error("Load() with a file as STATIC_DIR = nil, want error")
	}
}
