package semver

import (
	"strings"

	"semver-resolver/internal/domain"
)

// Constraint represents a parsed version range constraint.
type Constraint struct {
	raw        string
	predicates []predicate
}

// Matches reports whether v satisfies the constraint.
func (c Constraint) Matches(v Version) bool {
	for _, p := range c.predicates {
		if p(v) {
			return true
		}
	}
	return false
}

func (c Constraint) String() string { return c.raw }

type predicate func(Version) bool

// ParseConstraint parses a range expression into a Constraint.
func ParseConstraint(expr string) (Constraint, error) {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return Constraint{}, domain.NewError(domain.ErrInvalidConstraint, "empty constraint", nil)
	}
	orParts := strings.Split(expr, "||")
	var preds []predicate
	for _, part := range orParts {
		part = strings.TrimSpace(part)
		if part == "" {
			return Constraint{}, domain.NewError(domain.ErrInvalidConstraint, "empty clause in constraint", nil)
		}
		p, err := parseClause(part)
		if err != nil {
			return Constraint{}, err
		}
		preds = append(preds, p)
	}
	return Constraint{raw: expr, predicates: preds}, nil
}

func parseClause(s string) (predicate, error) {
	// hyphen range: "1.0.0 - 2.0.0"
	if i := strings.Index(s, " - "); i >= 0 {
		loStr := strings.TrimSpace(s[:i])
		hiStr := strings.TrimSpace(s[i+3:])
		lo, err := Parse(loStr)
		if err != nil {
			return nil, err
		}
		hi, err := Parse(hiStr)
		if err != nil {
			return nil, err
		}
		return func(v Version) bool {
			return Compare(v, lo) >= 0 && Compare(v, hi) <= 0
		}, nil
	}
	// space-separated conjunctive comparators: ">=1.0.0 <2.0.0"
	fields := strings.Fields(s)
	if len(fields) > 1 {
		var subs []predicate
		for _, f := range fields {
			p, err := parseComparator(f)
			if err != nil {
				return nil, err
			}
			subs = append(subs, p)
		}
		return func(v Version) bool {
			for _, p := range subs {
				if !p(v) {
					return false
				}
			}
			return true
		}, nil
	}
	return parseComparator(s)
}

func parseComparator(s string) (predicate, error) {
	for _, op := range []string{">=", "<=", "!=", ">", "<", "=", "^", "~>", "~"} {
		if strings.HasPrefix(s, op) {
			rest := strings.TrimSpace(s[len(op):])
			return buildPredicate(op, rest)
		}
	}
	// bare version means "="
	return buildPredicate("=", s)
}

func buildPredicate(op, rest string) (predicate, error) {
	v, err := Parse(rest)
	if err != nil {
		return nil, domain.NewError(domain.ErrInvalidConstraint, "invalid version in constraint: "+rest, nil)
	}
	switch op {
	case "=":
		return func(x Version) bool { return Equal(x, v) }, nil
	case "!=":
		return func(x Version) bool { return !Equal(x, v) }, nil
	case ">":
		return func(x Version) bool { return Compare(x, v) > 0 }, nil
	case ">=":
		return func(x Version) bool { return Compare(x, v) >= 0 }, nil
	case "<":
		return func(x Version) bool { return Compare(x, v) < 0 }, nil
	case "<=":
		return func(x Version) bool { return Compare(x, v) <= 0 }, nil
	case "~":
		return tilde(v), nil
	case "~>":
		return pessimistic(v), nil
	case "^":
		return caret(v), nil
	default:
		return nil, domain.NewError(domain.ErrInvalidConstraint, "unknown operator: "+op, nil)
	}
}

// tilde: allow patch-level changes for the stated minor (e.g. ~1.2.3 => >=1.2.3 <1.3.0).
func tilde(v Version) predicate {
	upper := Version{Major: v.Major, Minor: v.Minor + 1, Patch: 0}
	return func(x Version) bool {
		return Compare(x, v) >= 0 && Compare(x, upper) < 0
	}
}

// pessimistic (~>): allow changes at the least significant specified level.
func pessimistic(v Version) predicate {
	var upper Version
	if v.Minor > 0 || v.Patch > 0 {
		upper = Version{Major: v.Major, Minor: v.Minor + 1, Patch: 0}
	} else {
		upper = Version{Major: v.Major + 1, Minor: 0, Patch: 0}
	}
	return func(x Version) bool {
		return Compare(x, v) >= 0 && Compare(x, upper) < 0
	}
}

// caret: allow changes that do not modify the left-most non-zero element.
func caret(v Version) predicate {
	var upper Version
	switch {
	case v.Major > 0:
		upper = Version{Major: v.Major + 1, Minor: 0, Patch: 0}
	case v.Minor > 0:
		upper = Version{Major: 0, Minor: v.Minor + 1, Patch: 0}
	default:
		upper = Version{Major: 0, Minor: 0, Patch: v.Patch + 1}
	}
	return func(x Version) bool {
		return Compare(x, v) >= 0 && Compare(x, upper) < 0
	}
}
