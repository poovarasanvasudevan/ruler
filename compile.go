package ruler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// Field names event-ruler refuses inside a real $or relationship.
var reservedOrNames = map[string]struct{}{
	"exactly":                 {},
	"equals-ignore-case":      {},
	"prefix":                  {},
	"suffix":                  {},
	"anything-but":            {},
	"exists":                  {},
	"wildcard":                {},
	"numeric":                 {},
	"cidr":                    {},
	"=":                       {},
	"<":                       {},
	"<=":                      {},
	">":                       {},
	">=":                      {},
	"regex":                   {},
	"not-wildcard":            {},
	"not-equals-ignore-case":  {},
	"date-after":              {},
	"date-on-or-after":        {},
	"date-before":             {},
	"date-on-or-before":       {},
	"in-date-range":           {},
	"ip-address-in-range":     {},
	"ip-address-not-in-range": {},
}

const maxRuleFields = 256

type compiled struct {
	branches []map[string][]Pattern
}

func compileRule(source string, orMode bool, cfg machineConfig) ([][]fieldConstraint, error) {
	dec := json.NewDecoder(strings.NewReader(source))
	dec.UseNumber()
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return nil, err
	}
	if !cfg.ignoreTrailing {
		if err := rejectTrailing(dec); err != nil {
			return nil, err
		}
	}
	trim := bytes.TrimSpace(raw)
	if len(trim) == 0 || trim[0] != '{' {
		return nil, fmt.Errorf("filter is not an object")
	}
	comp, err := parseObject(raw, "", orMode, false, cfg.overridePaths)
	if err != nil {
		return nil, err
	}
	if len(comp.branches) == 0 {
		return nil, fmt.Errorf("empty objects are not allowed")
	}
	out := make([][]fieldConstraint, 0, len(comp.branches))
	for _, branch := range comp.branches {
		if len(branch) == 0 {
			return nil, fmt.Errorf("empty objects are not allowed")
		}
		if len(branch) > maxRuleFields {
			return nil, fmt.Errorf("rule exceeds max value of %d fields", maxRuleFields)
		}
		out = append(out, constraintsOf(branch))
	}
	return out, nil
}

func rejectTrailing(dec *json.Decoder) error {
	var extra json.RawMessage
	err := dec.Decode(&extra)
	if err == io.EOF {
		return nil
	}
	if err != nil {
		return err
	}
	return fmt.Errorf("filter must be a single JSON object; found content after it")
}

func parseObject(raw json.RawMessage, prefix string, orMode, insideOr, override bool) (compiled, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return compiled{}, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return compiled{}, fmt.Errorf("filter is not an object")
	}
	var result compiled
	sawField := false
	for dec.More() {
		sawField = true
		keyTok, err := dec.Token()
		if err != nil {
			return compiled{}, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return compiled{}, fmt.Errorf("object key must be a string")
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return compiled{}, err
		}
		if orMode && key == "$or" {
			alt, err := parseOr(val, prefix, override)
			if err != nil {
				return compiled{}, err
			}
			result, err = cross(result, alt, override)
			if err != nil {
				return compiled{}, err
			}
			continue
		}
		if insideOr {
			if _, reserved := reservedOrNames[key]; reserved {
				return compiled{}, fmt.Errorf("%s is a reserved field name which cannot be used inside $or", key)
			}
		}
		full := joinPath(prefix, key)
		switch jsonKind(val) {
		case kindObject:
			child, err := parseObject(val, full, orMode, insideOr, override)
			if err != nil {
				return compiled{}, err
			}
			result, err = cross(result, child, override)
			if err != nil {
				return compiled{}, err
			}
		case kindArray:
			pats, err := parseMatchArray(val)
			if err != nil {
				return compiled{}, err
			}
			result, err = result.addField(full, pats, override)
			if err != nil {
				return compiled{}, err
			}
		default:
			return compiled{}, fmt.Errorf("%q must be an object or an array", key)
		}
	}
	end, err := dec.Token()
	if err != nil {
		return compiled{}, err
	}
	if d, ok := end.(json.Delim); !ok || d != '}' {
		return compiled{}, fmt.Errorf("filter is not an object")
	}
	if !sawField {
		return compiled{}, fmt.Errorf("empty objects are not allowed")
	}
	return result, nil
}

func parseOr(raw json.RawMessage, prefix string, override bool) (compiled, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return compiled{}, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return compiled{}, fmt.Errorf("it must be an array followed with $or")
	}
	var alts compiled
	n := 0
	for dec.More() {
		n++
		var elem json.RawMessage
		if err := dec.Decode(&elem); err != nil {
			return compiled{}, err
		}
		if jsonKind(elem) != kindObject {
			return compiled{}, fmt.Errorf("only JSON object is allowed in array of $or relationship")
		}
		child, err := parseObject(elem, prefix, true, true, override)
		if err != nil {
			return compiled{}, err
		}
		alts.branches = append(alts.branches, child.branches...)
	}
	end, err := dec.Token()
	if err != nil {
		return compiled{}, err
	}
	if d, ok := end.(json.Delim); !ok || d != ']' {
		return compiled{}, fmt.Errorf("it must be an array followed with $or")
	}
	if n < 2 {
		return compiled{}, fmt.Errorf("there must be at least 2 objects in $or relationship")
	}
	return alts, nil
}

func (c compiled) addField(path string, pats []Pattern, override bool) (compiled, error) {
	if len(pats) == 0 {
		return compiled{}, fmt.Errorf("empty arrays are not allowed")
	}
	branches := c.branches
	if len(branches) == 0 {
		branches = []map[string][]Pattern{make(map[string][]Pattern)}
	}
	out := make([]map[string][]Pattern, 0, len(branches))
	for _, b := range branches {
		m := clonePatterns(b)
		if _, exists := m[path]; exists && !override {
			return compiled{}, fmt.Errorf("path `%s` cannot be allowed multiple times", path)
		}
		m[path] = pats
		out = append(out, m)
	}
	return compiled{branches: out}, nil
}

func cross(base, alt compiled, override bool) (compiled, error) {
	if len(base.branches) == 0 {
		return alt, nil
	}
	if len(alt.branches) == 0 {
		return base, nil
	}
	var out compiled
	for _, b := range base.branches {
		for _, a := range alt.branches {
			m := clonePatterns(b)
			for k, v := range a {
				if _, exists := m[k]; exists && !override {
					return compiled{}, fmt.Errorf("path `%s` cannot be allowed multiple times", k)
				}
				m[k] = v
			}
			out.branches = append(out.branches, m)
		}
	}
	return out, nil
}

func clonePatterns(in map[string][]Pattern) map[string][]Pattern {
	out := make(map[string][]Pattern, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func joinPath(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "." + key
}

type valueKindJSON int

const (
	kindOther valueKindJSON = iota
	kindObject
	kindArray
)

func jsonKind(raw json.RawMessage) valueKindJSON {
	trim := bytes.TrimSpace(raw)
	if len(trim) == 0 {
		return kindOther
	}
	switch trim[0] {
	case '{':
		return kindObject
	case '[':
		return kindArray
	default:
		return kindOther
	}
}

func parseMatchArray(raw json.RawMessage) ([]Pattern, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '[' {
		return nil, fmt.Errorf("match value must be an array")
	}
	var pats []Pattern
	for dec.More() {
		var elem json.RawMessage
		if err := dec.Decode(&elem); err != nil {
			return nil, err
		}
		parsed, err := parseMatchValue(elem)
		if err != nil {
			return nil, err
		}
		pats = append(pats, parsed...)
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if len(pats) == 0 {
		return nil, fmt.Errorf("empty arrays are not allowed")
	}
	return pats, nil
}

func parseMatchValue(raw json.RawMessage) ([]Pattern, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch v := tok.(type) {
	case string:
		if ip, ok := parseIP(v); ok {
			return []Pattern{{typ: patIP, ip: ip, text: v}}, nil
		}
		return []Pattern{ExactString(v)}, nil
	case json.Number:
		var pats []Pattern
		if n, ok := parseComparable(v.String()); ok {
			pats = append(pats, Pattern{typ: patNumericEq, num: n})
		}
		pats = append(pats, ExactLiteral(v.String()))
		return pats, nil
	case bool:
		return []Pattern{ExactBool(v)}, nil
	case nil:
		return []Pattern{ExactNull()}, nil
	case json.Delim:
		if v != '{' {
			return nil, fmt.Errorf("match value must be string, number, true, false, null, or a match expression")
		}
		p, err := parseMatchExpr(dec)
		if err != nil {
			return nil, err
		}
		return []Pattern{p}, nil
	default:
		return nil, fmt.Errorf("match value must be string, number, true, false, null, or a match expression")
	}
}

func parseMatchExpr(dec *json.Decoder) (Pattern, error) {
	if !dec.More() {
		return Pattern{}, fmt.Errorf("match expression name not found")
	}
	keyTok, err := dec.Token()
	if err != nil {
		return Pattern{}, err
	}
	name, ok := keyTok.(string)
	if !ok {
		return Pattern{}, fmt.Errorf("match expression name not found")
	}
	var raw json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return Pattern{}, err
	}
	if dec.More() {
		return Pattern{}, fmt.Errorf("only one key allowed in match expression")
	}
	if _, err := dec.Token(); err != nil {
		return Pattern{}, err
	}
	switch name {
	case "exactly":
		s, err := expectString(raw, "exact match pattern must be a string")
		if err != nil {
			return Pattern{}, err
		}
		return ExactString(s), nil
	case "prefix":
		return parsePrefixExpr(raw)
	case "suffix":
		return parseSuffixExpr(raw)
	case "equals-ignore-case":
		s, err := expectString(raw, "equals-ignore-case match pattern must be a string")
		if err != nil {
			return Pattern{}, err
		}
		return EqualsIgnoreCase(s), nil
	case "wildcard":
		s, err := expectString(raw, "wildcard match pattern must be a string")
		if err != nil {
			return Pattern{}, err
		}
		return Wildcard(s)
	case "numeric":
		return parseNumericExpr(raw)
	case "cidr":
		s, err := expectString(raw, "cidr match pattern must be a string")
		if err != nil {
			return Pattern{}, err
		}
		return CIDR(s)
	case "exists":
		return parseExistsExpr(raw)
	case "anything-but":
		return parseAnythingBut(raw)
	default:
		return Pattern{}, fmt.Errorf("unrecognized match type %s", name)
	}
}

func parsePrefixExpr(raw json.RawMessage) (Pattern, error) {
	if jsonKind(raw) == kindObject {
		s, err := nestedStringOp(raw, "equals-ignore-case", "prefix", "equals-ignore-case match pattern must be a string")
		if err != nil {
			return Pattern{}, err
		}
		return PrefixEqualsIgnoreCase(s), nil
	}
	s, err := expectString(raw, "prefix match pattern must be a string")
	if err != nil {
		return Pattern{}, err
	}
	return Prefix(s), nil
}

func parseSuffixExpr(raw json.RawMessage) (Pattern, error) {
	if jsonKind(raw) == kindObject {
		s, err := nestedStringOp(raw, "equals-ignore-case", "suffix", "equals-ignore-case match pattern must be a string")
		if err != nil {
			return Pattern{}, err
		}
		return SuffixEqualsIgnoreCase(s), nil
	}
	s, err := expectString(raw, "suffix match pattern must be a string")
	if err != nil {
		return Pattern{}, err
	}
	return Suffix(s), nil
}

func nestedStringOp(raw json.RawMessage, wantKey, parent, typeErr string) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return "", fmt.Errorf("%s expression name not found", parent)
	}
	if !dec.More() {
		return "", fmt.Errorf("%s expression name not found", parent)
	}
	keyTok, err := dec.Token()
	if err != nil {
		return "", err
	}
	key, ok := keyTok.(string)
	if !ok {
		return "", fmt.Errorf("%s expression name not found", parent)
	}
	if key != wantKey {
		return "", fmt.Errorf("unsupported %s pattern: %s", parent, key)
	}
	var val json.RawMessage
	if err := dec.Decode(&val); err != nil {
		return "", err
	}
	if dec.More() {
		return "", fmt.Errorf("only one key allowed in match expression")
	}
	if _, err := dec.Token(); err != nil {
		return "", err
	}
	return expectString(val, typeErr)
}

func parseExistsExpr(raw json.RawMessage) (Pattern, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return Pattern{}, err
	}
	b, ok := tok.(bool)
	if !ok {
		return Pattern{}, fmt.Errorf("exists match pattern must be either true or false")
	}
	return Exists(b), nil
}

func parseNumericExpr(raw json.RawMessage) (Pattern, error) {
	if jsonKind(raw) != kindArray {
		return Pattern{}, fmt.Errorf("value of numeric must be an array")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if _, err := dec.Token(); err != nil {
		return Pattern{}, err
	}
	if !dec.More() {
		return Pattern{}, fmt.Errorf("invalid member in numeric match")
	}
	opTok, err := dec.Token()
	if err != nil {
		return Pattern{}, err
	}
	op, ok := opTok.(string)
	if !ok {
		return Pattern{}, fmt.Errorf("invalid member in numeric match: %v", opTok)
	}
	if !dec.More() {
		return Pattern{}, fmt.Errorf("value of %s must be numeric", op)
	}
	nTok, err := dec.Token()
	if err != nil {
		return Pattern{}, err
	}
	num, ok := nTok.(json.Number)
	if !ok {
		return Pattern{}, fmt.Errorf("value of %s must be numeric", op)
	}
	value, ok := parseComparable(num.String())
	if !ok {
		return Pattern{}, fmt.Errorf("cannot compare number : %s", num.String())
	}
	switch op {
	case "=":
		if dec.More() {
			return Pattern{}, fmt.Errorf("too many elements in numeric expression")
		}
		return NumericEquals(value)
	case "<":
		if dec.More() {
			return Pattern{}, fmt.Errorf("too many elements in numeric expression")
		}
		return LessThan(value)
	case "<=":
		if dec.More() {
			return Pattern{}, fmt.Errorf("too many elements in numeric expression")
		}
		return LessThanOrEqual(value)
	case ">", ">=":
		openBottom := op == ">"
		if !dec.More() {
			if openBottom {
				return GreaterThan(value)
			}
			return GreaterThanOrEqual(value)
		}
		op2Tok, err := dec.Token()
		if err != nil {
			return Pattern{}, err
		}
		op2, ok := op2Tok.(string)
		if !ok || (op2 != "<" && op2 != "<=") {
			return Pattern{}, fmt.Errorf("bad numeric range operator: %v", op2Tok)
		}
		if !dec.More() {
			return Pattern{}, fmt.Errorf("value of %s must be numeric", op2)
		}
		n2Tok, err := dec.Token()
		if err != nil {
			return Pattern{}, err
		}
		num2, ok := n2Tok.(json.Number)
		if !ok {
			return Pattern{}, fmt.Errorf("value of %s must be numeric", op2)
		}
		top, ok := parseComparable(num2.String())
		if !ok {
			return Pattern{}, fmt.Errorf("cannot compare number : %s", num2.String())
		}
		if dec.More() {
			return Pattern{}, fmt.Errorf("too many terms in numeric range expression")
		}
		return Between(value, openBottom, top, op2 == "<")
	default:
		return Pattern{}, fmt.Errorf("unrecognized numeric range operator: %s", op)
	}
}

func parseAnythingBut(raw json.RawMessage) (Pattern, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return Pattern{}, err
	}
	d, isDelim := tok.(json.Delim)
	if !isDelim || d != '{' {
		return parseAnythingButValues(raw, "value")
	}
	if !dec.More() {
		return Pattern{}, fmt.Errorf("anything-but expression name not found")
	}
	keyTok, err := dec.Token()
	if err != nil {
		return Pattern{}, err
	}
	key, ok := keyTok.(string)
	if !ok {
		return Pattern{}, fmt.Errorf("anything-but expression name not found")
	}
	switch key {
	case "equals-ignore-case", "prefix", "suffix", "wildcard":
	default:
		return Pattern{}, fmt.Errorf("unsupported anything-but pattern: %s", key)
	}
	var inner json.RawMessage
	if err := dec.Decode(&inner); err != nil {
		return Pattern{}, err
	}
	if dec.More() {
		return Pattern{}, fmt.Errorf("only one key allowed in match expression")
	}
	return parseAnythingButValues(inner, key)
}

func parseAnythingButValues(raw json.RawMessage, mode string) (Pattern, error) {
	if jsonKind(raw) == kindArray {
		return parseAnythingButList(raw, mode)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return Pattern{}, err
	}
	switch mode {
	case "value":
		switch v := tok.(type) {
		case string:
			return AnythingButStrings(v)
		case json.Number:
			n, ok := parseComparable(v.String())
			if !ok {
				return Pattern{}, fmt.Errorf("cannot compare number : %s", v.String())
			}
			return AnythingButNumbers(n)
		default:
			return Pattern{}, fmt.Errorf("value of anything-but must be an array or single string/number value")
		}
	case "equals-ignore-case":
		s, ok := tok.(string)
		if !ok {
			return Pattern{}, fmt.Errorf("inside anything-but/equals-ignore-case list, number|start|null|boolean is not supported")
		}
		return AnythingButEqualsIgnoreCase(s)
	case "prefix", "suffix":
		s, ok := tok.(string)
		if !ok {
			return Pattern{}, fmt.Errorf("prefix/suffix match pattern must be a string")
		}
		if mode == "prefix" {
			return AnythingButPrefix(s)
		}
		return AnythingButSuffix(s)
	case "wildcard":
		s, ok := tok.(string)
		if !ok {
			return Pattern{}, fmt.Errorf("wildcard match pattern must be a string")
		}
		return AnythingButWildcard(s)
	default:
		return Pattern{}, fmt.Errorf("unsupported anything-but pattern: %s", mode)
	}
}

func parseAnythingButList(raw json.RawMessage, mode string) (Pattern, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if _, err := dec.Token(); err != nil {
		return Pattern{}, err
	}
	var texts []string
	var nums []float64
	sawString := false
	sawNumber := false
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return Pattern{}, err
		}
		switch mode {
		case "value":
			switch v := tok.(type) {
			case string:
				texts = append(texts, v)
				sawString = true
			case json.Number:
				n, ok := parseComparable(v.String())
				if !ok {
					return Pattern{}, fmt.Errorf("cannot compare number : %s", v.String())
				}
				nums = append(nums, n)
				sawNumber = true
			default:
				return Pattern{}, fmt.Errorf("inside anything but list, start|null|boolean is not supported")
			}
		case "equals-ignore-case":
			s, ok := tok.(string)
			if !ok {
				return Pattern{}, fmt.Errorf("inside anything-but/equals-ignore-case list, number|start|null|boolean is not supported")
			}
			texts = append(texts, s)
		case "wildcard":
			s, ok := tok.(string)
			if !ok {
				return Pattern{}, fmt.Errorf("wildcard match pattern must be a string")
			}
			texts = append(texts, s)
		default:
			s, ok := tok.(string)
			if !ok {
				return Pattern{}, fmt.Errorf("prefix/suffix match pattern must be a string")
			}
			texts = append(texts, s)
		}
	}
	if _, err := dec.Token(); err != nil {
		return Pattern{}, err
	}
	switch mode {
	case "value":
		if sawString == sawNumber {
			return Pattern{}, fmt.Errorf("inside anything but list, either all values are number or string, mixed type is not supported")
		}
		if sawNumber {
			return AnythingButNumbers(nums...)
		}
		return AnythingButStrings(texts...)
	case "equals-ignore-case":
		return AnythingButEqualsIgnoreCase(texts...)
	case "prefix":
		return AnythingButPrefix(texts...)
	case "suffix":
		return AnythingButSuffix(texts...)
	case "wildcard":
		return AnythingButWildcard(texts...)
	default:
		return Pattern{}, fmt.Errorf("unsupported anything-but pattern: %s", mode)
	}
}

func expectString(raw json.RawMessage, msg string) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return "", err
	}
	s, ok := tok.(string)
	if !ok {
		return "", fmt.Errorf("%s", msg)
	}
	return s, nil
}
