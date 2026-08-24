package semver

import (
	"strconv"
	"strings"

	"semver-resolver/internal/domain"
)

// validatePrerelease enforces the semver 2.0.0 rules for pre-release
// identifiers: numeric identifiers must not contain leading zeroes. This is
// the "complete comparison rule" applied at parse time so that versions like
// 1.0.0-01 are rejected rather than silently mis-ordered against 1.0.0-1.
func validatePrerelease(ids []string) error {
	for _, id := range ids {
		if isNumericIdentifier(id) && len(id) > 1 && strings.HasPrefix(id, "0") {
			return domain.NewError(domain.ErrInvalidSemver,
				"invalid semver: leading zero in numeric prerelease identifier "+id, nil)
		}
	}
	return nil
}

// isNumericIdentifier reports whether id consists solely of ASCII digits and
// is therefore compared numerically during precedence ordering.
func isNumericIdentifier(id string) bool {
	if id == "" {
		return false
	}
	for _, c := range id {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// numericValue returns the numeric value of a prerelease identifier and a bool
// indicating whether it is numeric. Centralises the spec rule so comparison
// and validation share one definition of "numeric identifier".
func numericValue(id string) (int64, bool) {
	if !isNumericIdentifier(id) {
		return 0, false
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}
