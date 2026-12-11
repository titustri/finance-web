// Package money memformat nilai uang Rupiah (int64).
package money

import "strconv"

// Format mengubah 1250000 menjadi "Rp 1.250.000".
func Format(v int64) string {
	neg := v < 0
	digits := strconv.FormatUint(absUint(v), 10)

	out := make([]byte, 0, len(digits)+len(digits)/3+4)
	if neg {
		out = append(out, '-')
	}
	out = append(out, "Rp "...)
	for i := range len(digits) {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, digits[i])
	}
	return string(out)
}

// absUint aman untuk math.MinInt64, yang tidak punya pasangan positif di int64.
func absUint(v int64) uint64 {
	if v < 0 {
		return uint64(-(v + 1)) + 1
	}
	return uint64(v)
}

// Ringkas: nominal pendek untuk sel heatmap ("1,2jt", "850rb", "1M"), 1 desimal dibulatkan half-up;
// satuan dipilih setelah pembulatan supaya 999.950 jadi "1jt", bukan "1000rb".
func Ringkas(v int64) string {
	for _, s := range []struct {
		nilai  int64
		satuan string
	}{{1_000_000_000, "M"}, {1_000_000, "jt"}, {1_000, "rb"}} {
		if d := (v*10 + s.nilai/2) / s.nilai; d >= 10 {
			if d%10 == 0 {
				return strconv.FormatInt(d/10, 10) + s.satuan
			}
			return strconv.FormatInt(d/10, 10) + "," + strconv.FormatInt(d%10, 10) + s.satuan
		}
	}
	return strconv.FormatInt(v, 10)
}
