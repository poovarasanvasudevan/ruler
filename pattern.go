package ruler

import (
	"bytes"
	"fmt"
	"math"
	"net"
)

type patType int

const (
	patExact patType = iota
	patPrefix
	patPrefixFold
	patSuffix
	patSuffixFold
	patEqualsFold
	patWildcard
	patAnythingButString
	patAnythingButNumber
	patAnythingButFold
	patAnythingButPrefix
	patAnythingButSuffix
	patAnythingButWildcard
	patNumericEq
	patNumericRange
	patCIDR
	patIP
	patExists
	patAbsent
)

// Pattern is one alternative for a field value. Build patterns with the
// constructors in this file, or pass a JSON rule to Machine.AddRule.
type Pattern struct {
	typ        patType
	text       string
	stringVal  bool
	texts      []string
	num        float64
	nums       []float64
	bottom     float64
	top        float64
	openBottom bool
	openTop    bool
	ip         net.IP
	bits       int
	tokens     []wcToken
}

func (p Pattern) equal(o Pattern) bool {
	if p.typ != o.typ || p.text != o.text || p.stringVal != o.stringVal ||
		p.openBottom != o.openBottom || p.openTop != o.openTop || p.bits != o.bits ||
		len(p.texts) != len(o.texts) || len(p.nums) != len(o.nums) || len(p.tokens) != len(o.tokens) {
		return false
	}
	if !sameFloat(p.num, o.num) || !sameFloat(p.bottom, o.bottom) || !sameFloat(p.top, o.top) {
		return false
	}
	for i := range p.texts {
		if p.texts[i] != o.texts[i] {
			return false
		}
	}
	for i := range p.nums {
		if !sameFloat(p.nums[i], o.nums[i]) {
			return false
		}
	}
	for i := range p.tokens {
		if p.tokens[i] != o.tokens[i] {
			return false
		}
	}
	return bytes.Equal(p.ip, o.ip)
}

func sameFloat(a, b float64) bool {
	if math.IsNaN(a) || math.IsNaN(b) {
		return math.IsNaN(a) && math.IsNaN(b)
	}
	return a == b
}

// ExactString matches a JSON string exactly.
func ExactString(s string) Pattern {
	return Pattern{typ: patExact, text: s, stringVal: true}
}

// ExactNumber matches a JSON number with the same float64 value.
func ExactNumber(n float64) (Pattern, error) {
	if err := finite(n); err != nil {
		return Pattern{}, err
	}
	return Pattern{typ: patNumericEq, num: n}, nil
}

// ExactBool matches a JSON boolean.
func ExactBool(b bool) Pattern {
	text := "false"
	if b {
		text = "true"
	}
	return Pattern{typ: patExact, text: text}
}

// ExactNull matches JSON null.
func ExactNull() Pattern {
	return Pattern{typ: patExact, text: "null"}
}

// ExactLiteral matches the JSON text of a non-string value, such as the digits
// of a number that is not an exact float64.
func ExactLiteral(text string) Pattern {
	return Pattern{typ: patExact, text: text}
}

// Prefix matches strings that start with prefix.
func Prefix(prefix string) Pattern {
	return Pattern{typ: patPrefix, text: prefix}
}

// PrefixEqualsIgnoreCase matches strings that start with prefix, ignoring case.
func PrefixEqualsIgnoreCase(prefix string) Pattern {
	return Pattern{typ: patPrefixFold, text: prefix}
}

// Suffix matches strings that end with suffix.
func Suffix(suffix string) Pattern {
	return Pattern{typ: patSuffix, text: suffix}
}

// SuffixEqualsIgnoreCase matches strings that end with suffix, ignoring case.
func SuffixEqualsIgnoreCase(suffix string) Pattern {
	return Pattern{typ: patSuffixFold, text: suffix}
}

// EqualsIgnoreCase matches a string ignoring case.
func EqualsIgnoreCase(s string) Pattern {
	return Pattern{typ: patEqualsFold, text: s}
}

// Wildcard matches a string. '*' matches any run of characters, including an
// empty run. Consecutive '*' characters are rejected. '\*' is a literal
// asterisk and '\\' is a literal backslash.
func Wildcard(pattern string) (Pattern, error) {
	tokens, err := parseWildcard(pattern)
	if err != nil {
		return Pattern{}, err
	}
	return Pattern{typ: patWildcard, text: pattern, tokens: tokens}, nil
}

// AnythingButStrings matches every value except those strings.
func AnythingButStrings(values ...string) (Pattern, error) {
	if len(values) == 0 {
		return Pattern{}, fmt.Errorf("anything-but list must not be empty")
	}
	return Pattern{typ: patAnythingButString, texts: append([]string(nil), values...)}, nil
}

// AnythingButNumbers matches every value except those numbers.
func AnythingButNumbers(values ...float64) (Pattern, error) {
	if len(values) == 0 {
		return Pattern{}, fmt.Errorf("anything-but list must not be empty")
	}
	nums := make([]float64, len(values))
	for i, n := range values {
		if err := finite(n); err != nil {
			return Pattern{}, err
		}
		nums[i] = n
	}
	return Pattern{typ: patAnythingButNumber, nums: nums}, nil
}

// AnythingButEqualsIgnoreCase matches every value except strings equal to one
// of values, ignoring case.
func AnythingButEqualsIgnoreCase(values ...string) (Pattern, error) {
	if len(values) == 0 {
		return Pattern{}, fmt.Errorf("anything-but list must not be empty")
	}
	return Pattern{typ: patAnythingButFold, texts: append([]string(nil), values...)}, nil
}

// AnythingButPrefix matches every value except strings that start with one of
// the prefixes. An empty prefix is rejected.
func AnythingButPrefix(prefixes ...string) (Pattern, error) {
	if err := rejectEmpty(prefixes, "prefix"); err != nil {
		return Pattern{}, err
	}
	return Pattern{typ: patAnythingButPrefix, texts: append([]string(nil), prefixes...)}, nil
}

// AnythingButSuffix matches every value except strings that end with one of
// the suffixes. An empty suffix is rejected.
func AnythingButSuffix(suffixes ...string) (Pattern, error) {
	if err := rejectEmpty(suffixes, "suffix"); err != nil {
		return Pattern{}, err
	}
	return Pattern{typ: patAnythingButSuffix, texts: append([]string(nil), suffixes...)}, nil
}

// AnythingButWildcard matches every value except strings that match one of
// the wildcard patterns.
func AnythingButWildcard(patterns ...string) (Pattern, error) {
	if len(patterns) == 0 {
		return Pattern{}, fmt.Errorf("anything-but list must not be empty")
	}
	for _, pat := range patterns {
		if _, err := parseWildcard(pat); err != nil {
			return Pattern{}, err
		}
	}
	return Pattern{typ: patAnythingButWildcard, texts: append([]string(nil), patterns...)}, nil
}

// NumericEquals matches a JSON number equal to n.
func NumericEquals(n float64) (Pattern, error) {
	return ExactNumber(n)
}

// LessThan matches JSON numbers strictly less than n.
func LessThan(n float64) (Pattern, error) {
	if err := finite(n); err != nil {
		return Pattern{}, err
	}
	if n == -math.MaxFloat64 {
		return Pattern{}, fmt.Errorf("bottom must be less than top")
	}
	return Pattern{typ: patNumericRange, bottom: math.Inf(-1), top: n, openTop: true}, nil
}

// LessThanOrEqual matches JSON numbers less than or equal to n.
func LessThanOrEqual(n float64) (Pattern, error) {
	if err := finite(n); err != nil {
		return Pattern{}, err
	}
	if n == -math.MaxFloat64 {
		return Pattern{}, fmt.Errorf("bottom must be less than top")
	}
	return Pattern{typ: patNumericRange, bottom: math.Inf(-1), top: n}, nil
}

// GreaterThan matches JSON numbers strictly greater than n.
func GreaterThan(n float64) (Pattern, error) {
	if err := finite(n); err != nil {
		return Pattern{}, err
	}
	if n == math.MaxFloat64 {
		return Pattern{}, fmt.Errorf("bottom must be less than top")
	}
	return Pattern{typ: patNumericRange, bottom: n, top: math.Inf(1), openBottom: true}, nil
}

// GreaterThanOrEqual matches JSON numbers greater than or equal to n.
func GreaterThanOrEqual(n float64) (Pattern, error) {
	if err := finite(n); err != nil {
		return Pattern{}, err
	}
	if n == math.MaxFloat64 {
		return Pattern{}, fmt.Errorf("bottom must be less than top")
	}
	return Pattern{typ: patNumericRange, bottom: n, top: math.Inf(1)}, nil
}

// Between matches JSON numbers between bottom and top.
// openBottom makes the lower bound exclusive. openTop makes the upper bound exclusive.
func Between(bottom float64, openBottom bool, top float64, openTop bool) (Pattern, error) {
	if err := finite(bottom); err != nil {
		return Pattern{}, err
	}
	if err := finite(top); err != nil {
		return Pattern{}, err
	}
	if !(bottom < top) {
		return Pattern{}, fmt.Errorf("bottom must be less than top")
	}
	return Pattern{typ: patNumericRange, bottom: bottom, top: top, openBottom: openBottom, openTop: openTop}, nil
}

// CIDR matches an IP address string inside the CIDR block.
func CIDR(cidr string) (Pattern, error) {
	ip, bits, err := parseCIDR(cidr)
	if err != nil {
		return Pattern{}, err
	}
	return Pattern{typ: patCIDR, text: cidr, ip: ip, bits: bits}, nil
}

// Exists matches on whether a leaf value is present.
// Exists(true) matches when the field is a leaf. Exists(false) matches when
// that leaf is absent. A field whose value is an object or array is not a leaf,
// so Exists(false) matches it.
func Exists(present bool) Pattern {
	if present {
		return Pattern{typ: patExists}
	}
	return Pattern{typ: patAbsent}
}

func finite(n float64) error {
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return fmt.Errorf("cannot compare number")
	}
	return nil
}

func rejectEmpty(values []string, kind string) error {
	if len(values) == 0 {
		return fmt.Errorf("anything-but list must not be empty")
	}
	for _, v := range values {
		if v == "" {
			return fmt.Errorf("null %s not allowed", kind)
		}
	}
	return nil
}

func (p Pattern) matches(v leaf) bool {
	switch p.typ {
	case patExact:
		if p.stringVal {
			return v.kind == kindString && v.text == p.text
		}
		return v.kind != kindString && v.text == p.text
	case patPrefix:
		return v.kind == kindString && hasPrefix(v.text, p.text)
	case patPrefixFold:
		return v.kind == kindString && hasPrefixFold(v.text, p.text)
	case patSuffix:
		return v.kind == kindString && hasSuffix(v.text, p.text)
	case patSuffixFold:
		return v.kind == kindString && hasSuffixFold(v.text, p.text)
	case patEqualsFold:
		return v.kind == kindString && equalFold(v.text, p.text)
	case patWildcard:
		return v.kind == kindString && wildcardMatch(p.tokens, v.text)
	case patAnythingButString:
		if v.kind == kindString && containsString(p.texts, v.text) {
			return false
		}
		return true
	case patAnythingButNumber:
		if v.kind == kindNumber && v.numOK && containsFloat(p.nums, v.num) {
			return false
		}
		return true
	case patAnythingButFold:
		if v.kind == kindString {
			for _, t := range p.texts {
				if equalFold(v.text, t) {
					return false
				}
			}
		}
		return true
	case patAnythingButPrefix:
		if v.kind == kindString {
			for _, t := range p.texts {
				if hasPrefix(v.text, t) {
					return false
				}
			}
		}
		return true
	case patAnythingButSuffix:
		if v.kind == kindString {
			for _, t := range p.texts {
				if hasSuffix(v.text, t) {
					return false
				}
			}
		}
		return true
	case patAnythingButWildcard:
		if v.kind == kindString {
			for _, t := range p.texts {
				tokens, err := parseWildcard(t)
				if err == nil && wildcardMatch(tokens, v.text) {
					return false
				}
			}
		}
		return true
	case patNumericEq:
		return v.kind == kindNumber && v.numOK && v.num == p.num
	case patNumericRange:
		return v.kind == kindNumber && v.numOK && floatInRange(v.num, p.bottom, p.top, p.openBottom, p.openTop)
	case patCIDR:
		if v.kind != kindString {
			return false
		}
		ip, ok := parseIP(v.text)
		if !ok {
			return false
		}
		return ipInPrefix(ip, p.ip, p.bits)
	case patIP:
		if v.kind != kindString {
			return false
		}
		ip, ok := parseIP(v.text)
		if !ok {
			return false
		}
		return bytes.Equal(ip, p.ip)
	case patExists:
		return true
	default:
		return false
	}
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func containsFloat(list []float64, n float64) bool {
	for _, v := range list {
		if v == n {
			return true
		}
	}
	return false
}
