package config

import (
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"
)

// bcrypt hash dari "rahasia", cost 4.
const testHash = "$2a$04$8qbwxwgAxwDAyQ72rqhOTul6XQvoBJjm7.l9bwMpXM5AhXOvOVe3."

func setRequired(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_DSN", "u:p@tcp(127.0.0.1:3306)/keuangan?parseTime=true")
	t.Setenv("APP_USERNAME", "titus")
	t.Setenv("APP_PASSWORD_HASH", testHash)
}

func TestLoadDefaults(t *testing.T) {
	setRequired(t)
	for _, k := range []string{"APP_ENV", "APP_ADDR", "SESSION_TTL", "TZ", "TRUSTED_PROXIES"} {
		t.Setenv(k, "")
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Env != "dev" || cfg.Addr != ":8080" || cfg.SessionTTL != 168*time.Hour || cfg.Location.String() != "Asia/Jakarta" ||
		cfg.TrustedProxies != nil {
		t.Errorf("default salah: %+v", cfg)
	}
}

// F28: akun disimpan di DB, env akun hanya dipakai seed saat tabel akun kosong (dicek di service).
func TestLoadTanpaEnvAkun(t *testing.T) {
	setRequired(t)
	t.Setenv("APP_USERNAME", "")
	t.Setenv("APP_PASSWORD_HASH", "")
	if _, err := Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{"dsn kosong", map[string]string{"DATABASE_DSN": ""}, "DATABASE_DSN wajib diisi"},
		{"hash bukan bcrypt", map[string]string{"APP_PASSWORD_HASH": "plain"}, "bukan bcrypt hash"},
		{"env salah", map[string]string{"APP_ENV": "staging"}, "APP_ENV harus dev atau prod"},
		{"ttl salah", map[string]string{"SESSION_TTL": "seminggu"}, "SESSION_TTL"},
		{"ttl negatif", map[string]string{"SESSION_TTL": "-1h"}, "SESSION_TTL harus > 0"},
		{"tz salah", map[string]string{"TZ": "Mars/Base"}, "TZ"},
		{"trusted proxy salah", map[string]string{"TRUSTED_PROXIES": "10.0.0.1, proxy.lokal"}, "TRUSTED_PROXIES"},
		{"trusted proxy CIDR salah", map[string]string{"TRUSTED_PROXIES": "10.0.0.0/33"}, "TRUSTED_PROXIES"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setRequired(t)
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, mau mengandung %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadTrustedProxies(t *testing.T) {
	setRequired(t)
	t.Setenv("TRUSTED_PROXIES", " 10.0.0.1, 172.18.0.0/16 ,,::ffff:192.168.1.5, fd00::1/64")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []netip.Prefix{
		netip.MustParsePrefix("10.0.0.1/32"),
		netip.MustParsePrefix("172.18.0.0/16"),
		netip.MustParsePrefix("192.168.1.5/32"),
		netip.MustParsePrefix("fd00::/64"),
	}
	if !slices.Equal(cfg.TrustedProxies, want) {
		t.Errorf("TrustedProxies = %v, mau %v", cfg.TrustedProxies, want)
	}
}
