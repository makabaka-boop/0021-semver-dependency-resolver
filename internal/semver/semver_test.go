package semver

import "testing"

func TestCompare(t *testing.T) {
	vs := []string{"1.0.0-alpha", "1.0.0-alpha.1", "1.0.0-beta", "1.0.0", "1.0.1", "1.1.0", "2.0.0"}
	parsed := make([]Version, len(vs))
	for i, s := range vs {
		v, err := Parse(s)
		if err != nil {
			t.Fatalf("parse %q: %v", s, err)
		}
		parsed[i] = v
	}
	for i := 0; i < len(parsed)-1; i++ {
		if Compare(parsed[i], parsed[i+1]) >= 0 {
			t.Errorf("expected %q < %q", vs[i], vs[i+1])
		}
		if !Less(parsed[i], parsed[i+1]) {
			t.Errorf("Less(%q,%q) false", vs[i], vs[i+1])
		}
	}
}

func TestBuildMetadataIgnored(t *testing.T) {
	a, _ := Parse("1.2.3+build1")
	b, _ := Parse("1.2.3+build2")
	if Compare(a, b) != 0 || !Equal(a, b) {
		t.Fatal("build metadata should be ignored")
	}
}

func TestPrereleaseLowerThanRelease(t *testing.T) {
	a, _ := Parse("1.0.0-rc.1")
	b, _ := Parse("1.0.0")
	if Compare(a, b) >= 0 {
		t.Fatal("prerelease should be lower than release")
	}
}

func TestParseInvalid(t *testing.T) {
	for _, s := range []string{"", "1", "1.2", "01.2.3", "1.2.3.4", "v1.2.3", "1.2.3-"} {
		if _, err := Parse(s); err == nil {
			t.Errorf("expected error for %q", s)
		}
	}
}

func TestPrereleaseLeadingZeroRejected(t *testing.T) {
	for _, s := range []string{"1.0.0-01", "1.0.0-alpha.01", "1.0.0-1.02.3"} {
		if _, err := Parse(s); err == nil {
			t.Errorf("expected error for leading-zero prerelease %q", s)
		}
	}
}

func TestPrereleaseComparisonRules(t *testing.T) {
	cases := []struct {
		a, b string
		less bool
	}{
		{"1.0.0-alpha", "1.0.0-alpha.1", true},      // shorter list sorts first when prefix equal
		{"1.0.0-alpha.1", "1.0.0-alpha.beta", true}, // numeric < alphanumeric
		{"1.0.0-alpha.beta", "1.0.0-beta", true},    // lexicographic across identifiers
		{"1.0.0-1", "1.0.0-10", true},               // numeric comparison
		{"1.0.0-alpha", "1.0.0-alpha", false},       // equal
		{"1.0.0-11", "1.0.0-2", false},              // 11 > 2 numerically (not lexicographically)
	}
	for _, tc := range cases {
		a, _ := Parse(tc.a)
		b, _ := Parse(tc.b)
		if got := Less(a, b); got != tc.less {
			t.Errorf("Less(%q,%q)=%v want %v", tc.a, tc.b, got, tc.less)
		}
	}
}
