package ruler

import "fmt"

type wcToken struct {
	star bool
	lit  string
}

// parseWildcard splits a wildcard pattern. '*' matches any run of characters.
// '**' is rejected. '\*' is a literal asterisk and '\\' is a literal
// backslash. Any other backslash is rejected.
func parseWildcard(pat string) ([]wcToken, error) {
	var tokens []wcToken
	var b []byte
	flush := func() {
		if len(b) == 0 {
			return
		}
		tokens = append(tokens, wcToken{lit: string(b)})
		b = b[:0]
	}
	for i := 0; i < len(pat); i++ {
		c := pat[i]
		switch c {
		case '*':
			if i+1 < len(pat) && pat[i+1] == '*' {
				return nil, fmt.Errorf("consecutive wildcard characters at pos %d", i)
			}
			flush()
			tokens = append(tokens, wcToken{star: true})
		case '\\':
			if i+1 < len(pat) && (pat[i+1] == '*' || pat[i+1] == '\\') {
				b = append(b, pat[i+1])
				i++
				continue
			}
			return nil, fmt.Errorf("invalid escape character at pos %d", i)
		default:
			b = append(b, c)
		}
	}
	flush()
	return tokens, nil
}

func wildcardMatch(tokens []wcToken, s string) bool {
	return wildcardRec(tokens, 0, s)
}

func wildcardRec(tokens []wcToken, ti int, s string) bool {
	for ti < len(tokens) {
		tok := tokens[ti]
		if !tok.star {
			if len(s) < len(tok.lit) || s[:len(tok.lit)] != tok.lit {
				return false
			}
			s = s[len(tok.lit):]
			ti++
			continue
		}
		if ti == len(tokens)-1 {
			return true
		}
		next := tokens[ti+1]
		if next.star {
			return false
		}
		rest := tokens[ti+2:]
		for i := 0; i <= len(s); i++ {
			if len(s)-i < len(next.lit) {
				break
			}
			if s[i:i+len(next.lit)] == next.lit && wildcardRec(rest, 0, s[i+len(next.lit):]) {
				return true
			}
		}
		return false
	}
	return s == ""
}
