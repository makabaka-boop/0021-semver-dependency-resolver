package resolver

// Diagnostic explains a conflict and suggests a concrete fix. It is collected
// during resolution so the API can surface actionable guidance instead of a
// bare error code.
type Diagnostic struct {
	Package    string `json:"package"`
	Constraint string `json:"constraint,omitempty"`
	Reason     string `json:"reason"`
	Suggestion string `json:"suggestion"`
}

// Sources enumerates where a package version came from in the final set.
const (
	SourceDirect     = "direct"
	SourceTransitive = "transitive"
	SourceOverride   = "override"
)

// conflictDiagnostic builds a Diagnostic for a range-unsatisfiable failure,
// suggesting versions that would satisfy the constraint if only they existed.
func conflictDiagnostic(pkg string, cons string, available []string) Diagnostic {
	d := Diagnostic{
		Package:    pkg,
		Constraint: cons,
		Reason:     "no registered version of " + pkg + " satisfies " + cons,
	}
	if len(available) > 0 {
		d.Suggestion = "available versions of " + pkg + " are: " + joinComma(available) +
			"; register a version inside " + cons + " or relax the constraint"
	} else {
		d.Suggestion = "register at least one version of " + pkg + " that satisfies " + cons
	}
	return d
}

// missingDiagnostic builds a Diagnostic for a package with no registered versions.
func missingDiagnostic(pkg string) Diagnostic {
	return Diagnostic{
		Package:    pkg,
		Reason:     "package " + pkg + " is not registered",
		Suggestion: "register package " + pkg + " and at least one of its versions",
	}
}

// circularDiagnostic builds a Diagnostic for a dependency cycle.
func circularDiagnostic(pkg string, path []string) Diagnostic {
	d := Diagnostic{
		Package:    pkg,
		Reason:     "circular dependency involving " + pkg,
		Suggestion: "break the cycle by removing one of these dependency edges: " + joinComma(path),
	}
	return d
}

// conflictBetweenDiagnostic explains an unresolvable conflict between two
// constraints on the same package.
func conflictBetweenDiagnostic(pkg string, chosen string, required string) Diagnostic {
	return Diagnostic{
		Package:    pkg,
		Constraint: required,
		Reason:     pkg + " was already selected as " + chosen + " but " + required + " requires a different version",
		Suggestion: "relax one of the constraints on " + pkg + " or register a version satisfying both",
	}
}

// overrideConflictDiagnostic explains when a pinned override cannot be applied
// because it violates an accumulated constraint.
func overrideConflictDiagnostic(pkg string, pinned string, required string) Diagnostic {
	return Diagnostic{
		Package:    pkg,
		Constraint: required,
		Reason:     "override pins " + pkg + " to " + pinned + " but a dependency requires " + required,
		Suggestion: "change the override for " + pkg + " to a version satisfying " + required + ", or remove the override",
	}
}

func joinComma(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}
