package ruler

import (
	"math"
	"math/big"
	"strconv"
	"strings"
)

// parseComparable reports whether s is a JSON number that survives a round
// trip through float64 the way event-ruler's ComparableNumber does: parse as
// an exact decimal, convert to float64, and require that decimal to equal the
// decimal printed back from that float64.
func parseComparable(s string) (float64, bool) {
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	orig, ok := parseDecimalRat(s)
	if !ok {
		return 0, false
	}
	back, ok := parseDecimalRat(strconv.FormatFloat(f, 'g', -1, 64))
	if !ok || orig.Cmp(back) != 0 {
		return 0, false
	}
	return f, true
}

func parseDecimalRat(s string) (*big.Rat, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false
	}
	base := s
	exp := 0
	if i := strings.IndexAny(s, "eE"); i >= 0 {
		base = s[:i]
		n, err := strconv.Atoi(s[i+1:])
		if err != nil {
			return nil, false
		}
		exp = n
	}
	r, ok := new(big.Rat).SetString(base)
	if !ok {
		return nil, false
	}
	if exp == 0 {
		return r, true
	}
	mag := exp
	if mag < 0 {
		mag = -mag
	}
	pow := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(mag)), nil)
	pr := new(big.Rat).SetInt(pow)
	if exp > 0 {
		r.Mul(r, pr)
	} else {
		r.Quo(r, pr)
	}
	return r, true
}

func floatInRange(v, bottom, top float64, openBottom, openTop bool) bool {
	if openBottom {
		if !(v > bottom) {
			return false
		}
	} else if !(v >= bottom) {
		return false
	}
	if openTop {
		return v < top
	}
	return v <= top
}
