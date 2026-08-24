package domain

import "time"

// NowISO formats the current UTC time as RFC3339 with millisecond precision.
func NowISO() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00")
}

// ParseTime parses an ISO time, returning zero time on error.
func ParseTime(s string) time.Time {
	t, err := time.Parse("2006-01-02T15:04:05.000Z07:00", s)
	if err != nil {
		return time.Time{}
	}
	return t
}
