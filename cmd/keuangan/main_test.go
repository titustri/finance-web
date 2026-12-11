package main

import (
	"net/http"
	"testing"
	"time"
)

// Nilai dari tabel docs/architecture.md bagian 7a.
func TestServerTimeout(t *testing.T) {
	s := newServer(":0", http.NotFoundHandler())
	for _, c := range []struct {
		nama     string
		got, mau time.Duration
	}{
		{"ReadHeaderTimeout", s.ReadHeaderTimeout, 10 * time.Second},
		{"ReadTimeout", s.ReadTimeout, 30 * time.Second},
		{"WriteTimeout", s.WriteTimeout, 30 * time.Second},
		{"IdleTimeout", s.IdleTimeout, 120 * time.Second},
	} {
		if c.got != c.mau {
			t.Errorf("%s = %v, mau %v", c.nama, c.got, c.mau)
		}
	}
	if s.MaxHeaderBytes != 64<<10 {
		t.Errorf("MaxHeaderBytes = %d, mau 64 KB", s.MaxHeaderBytes)
	}
}
