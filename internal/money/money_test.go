package money

import (
	"math"
	"testing"
)

func TestFormat(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "Rp 0"},
		{999, "Rp 999"},
		{1000, "Rp 1.000"},
		{150000, "Rp 150.000"},
		{1250000, "Rp 1.250.000"},
		{-1000, "-Rp 1.000"},
		{math.MaxInt64, "Rp 9.223.372.036.854.775.807"},
		{math.MinInt64, "-Rp 9.223.372.036.854.775.808"},
	}
	for _, tt := range tests {
		if got := Format(tt.in); got != tt.want {
			t.Errorf("Format(%d) = %q, mau %q", tt.in, got, tt.want)
		}
	}
}

func TestRingkas(t *testing.T) {
	tests := map[int64]string{
		0:             "0",
		940:           "940",
		950:           "1rb",
		850_000:       "850rb",
		1_200_000:     "1,2jt",
		1_250_000:     "1,3jt", // half-up
		999_950:       "1jt",   // satuan dipilih setelah pembulatan
		1_000_000:     "1jt",
		12_345_678:    "12,3jt",
		2_500_000_000: "2,5M",
	}
	for v, want := range tests {
		if got := Ringkas(v); got != want {
			t.Errorf("Ringkas(%d) = %q, mau %q", v, got, want)
		}
	}
}
