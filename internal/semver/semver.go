// Package semver implements strict semantic version parsing and comparison.
package semver

import (
	"regexp"
	"strconv"
	"strings"

	"semver-resolver/internal/domain"
)

var re = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?(?:\+([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$`)

// Version is a parsed semantic version.
type Version struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease []string
	Build      string
	Raw        string
}

// Parse parses a strict semantic version string.
func Parse(s string) (Version, error) {
	s = strings.TrimSpace(s)
	m := re.FindStringSubmatch(s)
	if m == nil {
		return Version{}, domain.NewError(domain.ErrInvalidSemver, "invalid semver: "+s, nil)
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	patch, _ := strconv.Atoi(m[3])
	var pre []string
	if m[4] != "" {
		pre = strings.Split(m[4], ".")
		if err := validatePrerelease(pre); err != nil {
			return Version{}, err
		}
	}
	return Version{
		Major:      major,
		Minor:      minor,
		Patch:      patch,
		Prerelease: pre,
		Build:      m[5],
		Raw:        s,
	}, nil
}

// Compare returns -1, 0 or 1 comparing a to b following semver precedence.
// Build metadata is ignored.
func Compare(a, b Version) int {
	if a.Major != b.Major {
		return cmpInt(a.Major, b.Major)
	}
	if a.Minor != b.Minor {
		return cmpInt(a.Minor, b.Minor)
	}
	if a.Patch != b.Patch {
		return cmpInt(a.Patch, b.Patch)
	}
	return comparePrerelease(a.Prerelease, b.Prerelease)
}

func cmpInt(a, b int) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

func comparePrerelease(a, b []string) int {
	switch {
	case len(a) == 0 && len(b) == 0:
		return 0
	case len(a) == 0:
		return 1 // release > prerelease
	case len(b) == 0:
		return -1
	}
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] == b[i] {
			continue
		}
		ai, anum := numericValue(a[i])
		bi, bnum := numericValue(b[i])
		switch {
		case anum && bnum:
			if ai != bi {
				return cmpInt(int(ai), int(bi))
			}
		case anum:
			return -1 // numeric < alphanumeric
		case bnum:
			return 1
		default:
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return cmpInt(len(a), len(b))
}

// Less reports whether a < b.
func Less(a, b Version) bool { return Compare(a, b) < 0 }

// Equal reports precedence equality (ignoring build metadata).
func Equal(a, b Version) bool { return Compare(a, b) == 0 }

// String returns the raw version string.
func (v Version) String() string { return v.Raw }
