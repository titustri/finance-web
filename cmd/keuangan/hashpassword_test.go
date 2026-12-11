package main

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestHashPassword(t *testing.T) {
	var out bytes.Buffer
	if err := hashPassword(strings.NewReader("rahasia 123\n"), &out); err != nil {
		t.Fatalf("hashPassword: %v", err)
	}
	hash := strings.TrimSpace(out.String())
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("rahasia 123")); err != nil {
		t.Errorf("hash tidak cocok dengan password: %v", err)
	}
}

func TestHashPasswordKosong(t *testing.T) {
	for _, in := range []string{"", "\n"} {
		if err := hashPassword(strings.NewReader(in), &bytes.Buffer{}); err == nil {
			t.Errorf("input %q: mau error", in)
		}
	}
}
