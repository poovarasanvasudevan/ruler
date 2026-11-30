package ruler

import "sort"

// fieldConstraint is one field of a compiled rule branch. Patterns are OR.
// Fields of a branch are AND, evaluated in path order so an exists:false
// condition sees only the array choices made by earlier fields.
type fieldConstraint struct {
	path     string
	patterns []Pattern
}

func constraintsOf(branch map[string][]Pattern) []fieldConstraint {
	keys := make([]string, 0, len(branch))
	for k := range branch {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]fieldConstraint, len(keys))
	for i, k := range keys {
		out[i] = fieldConstraint{path: k, patterns: branch[k]}
	}
	return out
}

func sameConstraints(a, b []fieldConstraint) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].path != b[i].path || !samePatterns(a[i].patterns, b[i].patterns) {
			return false
		}
	}
	return true
}

func samePatterns(a, b []Pattern) bool {
	if len(a) != len(b) {
		return false
	}
	used := make([]bool, len(b))
	for _, p := range a {
		found := false
		for i, q := range b {
			if used[i] || !p.equal(q) {
				continue
			}
			used[i] = true
			found = true
			break
		}
		if !found {
			return false
		}
	}
	return true
}

func branchMatches(fields []fieldConstraint, event map[string][]leaf) bool {
	return assign(fields, 0, nil, event)
}

func assign(fields []fieldConstraint, i int, mem map[int]int, event map[string][]leaf) bool {
	if i == len(fields) {
		return true
	}
	field := fields[i]
	vals := event[field.path]
	for _, p := range field.patterns {
		if p.typ == patAbsent {
			if !anyConsistent(vals, mem) && assign(fields, i+1, mem, event) {
				return true
			}
			continue
		}
		for _, v := range vals {
			merged, ok := mergeMem(mem, v.mem)
			if !ok || !p.matches(v) {
				continue
			}
			if assign(fields, i+1, merged, event) {
				return true
			}
		}
	}
	return false
}

func anyConsistent(vals []leaf, mem map[int]int) bool {
	for _, v := range vals {
		if _, ok := mergeMem(mem, v.mem); ok {
			return true
		}
	}
	return false
}

func mergeMem(a, b map[int]int) (map[int]int, bool) {
	if len(a) == 0 && len(b) == 0 {
		return nil, true
	}
	out := make(map[int]int, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		if prev, ok := out[k]; ok && prev != v {
			return nil, false
		}
		out[k] = v
	}
	return out, true
}
