// Package config memuat dan memvalidasi konfigurasi dari env var.
package config

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type Config struct {
	Env          string
	Addr         string
	DatabaseDSN  string
	Username     string
	PasswordHash string
	SessionTTL   time.Duration
	Location     *time.Location
	// TrustedProxies: X-Forwarded-For hanya dipercaya dari alamat ini; kosong = header diabaikan.
	TrustedProxies []netip.Prefix
}

func Load() (Config, error) {
	cfg := Config{
		Env:          getenv("APP_ENV", "dev"),
		Addr:         getenv("APP_ADDR", ":8080"),
		DatabaseDSN:  os.Getenv("DATABASE_DSN"),
		Username:     os.Getenv("APP_USERNAME"),
		PasswordHash: os.Getenv("APP_PASSWORD_HASH"),
	}

	var errs []error
	// APP_USERNAME/APP_PASSWORD_HASH hanya wajib kalau tabel akun masih kosong; dicek saat seed (F28).
	if cfg.DatabaseDSN == "" {
		errs = append(errs, errors.New("DATABASE_DSN wajib diisi"))
	}
	if cfg.Env != "dev" && cfg.Env != "prod" {
		errs = append(errs, fmt.Errorf("APP_ENV harus dev atau prod, dapat %q", cfg.Env))
	}
	if cfg.PasswordHash != "" {
		if _, err := bcrypt.Cost([]byte(cfg.PasswordHash)); err != nil {
			errs = append(errs, fmt.Errorf("APP_PASSWORD_HASH bukan bcrypt hash: %w", err))
		}
	}

	ttl, err := time.ParseDuration(getenv("SESSION_TTL", "168h"))
	if err != nil {
		errs = append(errs, fmt.Errorf("SESSION_TTL: %w", err))
	} else if ttl <= 0 {
		errs = append(errs, errors.New("SESSION_TTL harus > 0"))
	}
	cfg.SessionTTL = ttl

	loc, err := time.LoadLocation(getenv("TZ", "Asia/Jakarta"))
	if err != nil {
		errs = append(errs, fmt.Errorf("TZ: %w", err))
	}
	cfg.Location = loc

	proxies, err := parseTrustedProxies(os.Getenv("TRUSTED_PROXIES"))
	if err != nil {
		errs = append(errs, fmt.Errorf("TRUSTED_PROXIES: %w", err))
	}
	cfg.TrustedProxies = proxies

	if len(errs) > 0 {
		return Config{}, fmt.Errorf("config tidak valid: %w", errors.Join(errs...))
	}
	return cfg, nil
}

// parseTrustedProxies: daftar IP/CIDR dipisah koma; IP tunggal jadi prefix /32 atau /128.
func parseTrustedProxies(s string) ([]netip.Prefix, error) {
	var hasil []netip.Prefix
	for _, v := range strings.Split(s, ",") {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if strings.Contains(v, "/") {
			p, err := netip.ParsePrefix(v)
			if err != nil {
				return nil, err
			}
			hasil = append(hasil, p.Masked())
			continue
		}
		a, err := netip.ParseAddr(v)
		if err != nil {
			return nil, err
		}
		a = a.Unmap()
		hasil = append(hasil, netip.PrefixFrom(a, a.BitLen()))
	}
	return hasil, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
