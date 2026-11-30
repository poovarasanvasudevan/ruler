package ruler

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

type leafKind int

const (
	kindString leafKind = iota
	kindNumber
	kindBool
	kindNull
)

// leaf is one scalar value found while projecting an event.
// mem records, for each ancestor array that contains this value inside an
// object or nested array, which element it came from.
type leaf struct {
	kind  leafKind
	text  string
	num   float64
	numOK bool
	mem   map[int]int
}

func projectEvent(source string) (map[string][]leaf, error) {
	dec := json.NewDecoder(strings.NewReader(source))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("event: %w", err)
	}
	d, ok := tok.(json.Delim)
	if !ok || d != '{' {
		return nil, fmt.Errorf("event must be a JSON object")
	}
	fields := make(map[string][]leaf)
	var seq int
	if err := walkObject(dec, nil, nil, fields, &seq); err != nil {
		return nil, err
	}
	var extra json.RawMessage
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("event must be a single JSON object")
		}
		return nil, fmt.Errorf("event: %w", err)
	}
	return fields, nil
}

func walkObject(dec *json.Decoder, path []string, mem map[int]int, fields map[string][]leaf, seq *int) error {
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := keyTok.(string)
		if !ok {
			return fmt.Errorf("event object key must be a string")
		}
		next := append(append([]string{}, path...), key)
		if err := readValue(dec, next, mem, fields, seq); err != nil {
			return err
		}
	}
	end, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := end.(json.Delim); !ok || d != '}' {
		return fmt.Errorf("event object was not closed")
	}
	return nil
}

func readValue(dec *json.Decoder, path []string, mem map[int]int, fields map[string][]leaf, seq *int) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); ok {
		switch d {
		case '{':
			return walkObject(dec, path, mem, fields, seq)
		case '[':
			return walkArray(dec, path, mem, fields, seq)
		default:
			return fmt.Errorf("unexpected delimiter in event")
		}
	}
	addLeaf(fields, path, mem, tok)
	return nil
}

func walkArray(dec *json.Decoder, path []string, mem map[int]int, fields map[string][]leaf, seq *int) error {
	id := *seq
	*seq++
	index := 0
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		if d, ok := tok.(json.Delim); ok && (d == '{' || d == '[') {
			child := withIndex(mem, id, index)
			var walkErr error
			if d == '{' {
				walkErr = walkObject(dec, path, child, fields, seq)
			} else {
				walkErr = walkArray(dec, path, child, fields, seq)
			}
			if walkErr != nil {
				return walkErr
			}
		} else if _, isDelim := tok.(json.Delim); isDelim {
			return fmt.Errorf("unexpected delimiter in event")
		} else {
			// Scalars in an array do not record that array's index. An array of
			// strings is an intersection. Objects inside an array stay tied to
			// the element they came from.
			addLeaf(fields, path, mem, tok)
		}
		index++
	}
	end, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := end.(json.Delim); !ok || d != ']' {
		return fmt.Errorf("event array was not closed")
	}
	return nil
}

func addLeaf(fields map[string][]leaf, path []string, mem map[int]int, tok json.Token) {
	lf := leafFrom(tok)
	lf.mem = cloneMem(mem)
	name := strings.Join(path, ".")
	fields[name] = append(fields[name], lf)
}

func leafFrom(tok json.Token) leaf {
	switch v := tok.(type) {
	case string:
		return leaf{kind: kindString, text: v}
	case json.Number:
		n, ok := parseComparable(v.String())
		return leaf{kind: kindNumber, text: v.String(), num: n, numOK: ok}
	case bool:
		if v {
			return leaf{kind: kindBool, text: "true"}
		}
		return leaf{kind: kindBool, text: "false"}
	case nil:
		return leaf{kind: kindNull, text: "null"}
	default:
		return leaf{}
	}
}

func withIndex(mem map[int]int, id, index int) map[int]int {
	out := cloneMem(mem)
	if out == nil {
		out = make(map[int]int, 1)
	}
	out[id] = index
	return out
}

func cloneMem(m map[int]int) map[int]int {
	if len(m) == 0 {
		return nil
	}
	out := make(map[int]int, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
