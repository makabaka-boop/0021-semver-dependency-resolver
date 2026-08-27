package semver

import "testing"

func mustParse(t *testing.T, s string) Version {
	t.Helper()
	v, err := Parse(s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return v
}

func TestConstraintCaret(t *testing.T) {
	c, err := ParseConstraint("^1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		v    string
		want bool
	}{
		{"1.2.3", true}, {"1.9.9", true}, {"1.3.0", true},
		{"2.0.0", false}, {"1.2.2", false},
	}
	for _, tc := range cases {
		if got := c.Matches(mustParse(t, tc.v)); got != tc.want {
			t.Errorf("^1.2.3 vs %s: got %v want %v", tc.v, got, tc.want)
		}
	}
}

func TestConstraintCaretZero(t *testing.T) {
	c, _ := ParseConstraint("^0.2.3")
	if !c.Matches(mustParse(t, "0.2.9")) {
		t.Error("0.2.9 should match ^0.2.3")
	}
	if c.Matches(mustParse(t, "0.3.0")) {
		t.Error("0.3.0 should not match ^0.2.3")
	}
}

func TestConstraintTilde(t *testing.T) {
	c, _ := ParseConstraint("~1.2.3")
	if !c.Matches(mustParse(t, "1.2.9")) {
		t.Error("1.2.9 should match ~1.2.3")
	}
	if c.Matches(mustParse(t, "1.3.0")) {
		t.Error("1.3.0 should not match ~1.2.3")
	}
}

func TestConstraintHyphen(t *testing.T) {
	c, _ := ParseConstraint("1.0.0 - 2.0.0")
	if !c.Matches(mustParse(t, "1.5.0")) || !c.Matches(mustParse(t, "2.0.0")) {
		t.Error("range match failure")
	}
	if c.Matches(mustParse(t, "2.0.1")) {
		t.Error("2.0.1 out of hyphen range")
	}
}

func TestConstraintOr(t *testing.T) {
	c, _ := ParseConstraint(">=1.0.0 <2.0.0 || >=3.0.0")
	if !c.Matches(mustParse(t, "1.5.0")) || !c.Matches(mustParse(t, "3.1.0")) {
		t.Error("or clause match failure")
	}
	if c.Matches(mustParse(t, "2.5.0")) {
		t.Error("2.5.0 should not match")
	}
}

func TestConstraintInvalid(t *testing.T) {
	for _, s := range []string{"", "bogus", ">=abc", "||"} {
		if _, err := ParseConstraint(s); err == nil {
			t.Errorf("expected error for %q", s)
		}
	}
}
