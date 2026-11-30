package ruler

import (
	"fmt"
	"sort"
	"sync"
)

// Machine is a set of named rules. AddRule compiles a rule into the machine.
// RulesForJSONEvent returns the names of every rule that matches an event.
// Matching is safe to call while another goroutine is not updating the machine.
// AddRule and DeleteRule take turns with matching.
type Machine struct {
	mu       sync.RWMutex
	cfg      machineConfig
	branches []storedBranch
}

type machineConfig struct {
	ignoreTrailing bool
	overridePaths  bool
}

type storedBranch struct {
	name   string
	fields []fieldConstraint
}

// Option changes how a machine compiles rules.
type Option func(*machineConfig)

// WithTrailingContentIgnored makes AddRule and DeleteRule accept a rule that
// has non-whitespace content after its closing brace. Check always rejects
// that content. The default rejects it, matching event-ruler 2.2.0.
func WithTrailingContentIgnored(ignore bool) Option {
	return func(cfg *machineConfig) {
		cfg.ignoreTrailing = ignore
	}
}

// WithDuplicatePathsOverridden controls a rule that names the same field path
// twice, including a nested path and a dotted key that compile to the same
// path. When true, the later value replaces the earlier one. When false, the
// rule is rejected. The default is true.
func WithDuplicatePathsOverridden(override bool) Option {
	return func(cfg *machineConfig) {
		cfg.overridePaths = override
	}
}

// New returns an empty machine.
func New(opts ...Option) *Machine {
	cfg := machineConfig{overridePaths: true}
	for _, opt := range opts {
		opt(&cfg)
	}
	return &Machine{cfg: cfg}
}

// AddRule compiles ruleJSON and stores it under name.
// Calling AddRule again with the same name and a different rule unions the
// two: the name matches when either rule matches.
func (m *Machine) AddRule(name, ruleJSON string) error {
	branches, err := compileForMachine(ruleJSON, m.cfg)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, fields := range branches {
		m.branches = append(m.branches, storedBranch{name: name, fields: fields})
	}
	return nil
}

// DeleteRule removes one copy of each branch that ruleJSON compiles to.
// The rule JSON should be the same JSON passed to AddRule. A pattern that
// was never added is ignored.
func (m *Machine) DeleteRule(name, ruleJSON string) error {
	branches, err := compileForMachine(ruleJSON, m.cfg)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, fields := range branches {
		for i, stored := range m.branches {
			if stored.name == name && sameConstraints(stored.fields, fields) {
				m.branches = append(m.branches[:i], m.branches[i+1:]...)
				break
			}
		}
	}
	return nil
}

// AddPatternRule stores a rule built with the Pattern constructors.
// Each map entry is a dotted field path. The patterns for a path are OR.
// Separate calls with the same name are OR across the whole rule.
func (m *Machine) AddPatternRule(name string, fields map[string][]Pattern) error {
	branch, err := normalizePatternRule(fields)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.branches = append(m.branches, storedBranch{name: name, fields: branch})
	return nil
}

// DeletePatternRule removes one copy of a pattern rule stored under name.
func (m *Machine) DeletePatternRule(name string, fields map[string][]Pattern) error {
	branch, err := normalizePatternRule(fields)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, stored := range m.branches {
		if stored.name == name && sameConstraints(stored.fields, branch) {
			m.branches = append(m.branches[:i], m.branches[i+1:]...)
			break
		}
	}
	return nil
}

// RulesForJSONEvent returns the sorted names of rules that match eventJSON.
// The event must be one JSON object. Two fields match together only when they
// can be satisfied by the same array elements.
func (m *Machine) RulesForJSONEvent(eventJSON string) ([]string, error) {
	event, err := projectEvent(eventJSON)
	if err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	seen := make(map[string]struct{})
	names := make([]string, 0)
	for _, branch := range m.branches {
		if _, ok := seen[branch.name]; ok {
			continue
		}
		if branchMatches(branch.fields, event) {
			seen[branch.name] = struct{}{}
			names = append(names, branch.name)
		}
	}
	sort.Strings(names)
	return names, nil
}

// IsEmpty reports whether the machine has no rules.
func (m *Machine) IsEmpty() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.branches) == 0
}

// MatchesRule reports whether eventJSON matches ruleJSON.
// It compiles the rule on each call. Use a Machine when matching many events.
func MatchesRule(eventJSON, ruleJSON string) (bool, error) {
	m := New()
	if err := m.AddRule("rule", ruleJSON); err != nil {
		return false, err
	}
	names, err := m.RulesForJSONEvent(eventJSON)
	if err != nil {
		return false, err
	}
	return len(names) > 0, nil
}

// Check reports whether ruleJSON is a valid rule. A nil error means it is valid.
// Trailing content after the rule object is always rejected.
func Check(ruleJSON string) error {
	_, err := compileForMachine(ruleJSON, machineConfig{overridePaths: true})
	return err
}

func compileForMachine(ruleJSON string, cfg machineConfig) ([][]fieldConstraint, error) {
	branches, err := compileRule(ruleJSON, true, cfg)
	if err == nil {
		return branches, nil
	}
	fallback, fallbackErr := compileRule(ruleJSON, false, cfg)
	if fallbackErr != nil {
		return nil, err
	}
	return fallback, nil
}

func normalizePatternRule(fields map[string][]Pattern) ([]fieldConstraint, error) {
	if len(fields) == 0 {
		return nil, fmt.Errorf("empty objects are not allowed")
	}
	if len(fields) > maxRuleFields {
		return nil, fmt.Errorf("rule exceeds max value of %d fields", maxRuleFields)
	}
	for path, pats := range fields {
		if path == "" {
			return nil, fmt.Errorf("field path must not be empty")
		}
		if len(pats) == 0 {
			return nil, fmt.Errorf("empty arrays are not allowed")
		}
	}
	return constraintsOf(fields), nil
}
