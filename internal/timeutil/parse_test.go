package timeutil

import (
	"math"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	type testCase struct {
		name        string
		input       string
		wantExact   int64 // used when exactMatch is true
		wantApprox  int64 // used when approxMatch is true (expected unix timestamp)
		exactMatch  bool
		approxMatch bool
		wantErr     bool
		tolerance   int64 // seconds of tolerance for approximate matches
	}

	now := time.Now().Unix()

	tests := []testCase{
		// 1. Relative duration minutes
		{
			name:        "relative duration minutes 5m",
			input:       "5m",
			wantApprox:  now - int64(5*time.Minute/time.Second),
			approxMatch: true,
			tolerance:   2,
		},
		// 2. Relative duration hours
		{
			name:        "relative duration hours 24h",
			input:       "24h",
			wantApprox:  now - int64(24*time.Hour/time.Second),
			approxMatch: true,
			tolerance:   2,
		},
		// 3. Relative duration large
		{
			name:        "relative duration large 168h",
			input:       "168h",
			wantApprox:  now - int64(168*time.Hour/time.Second),
			approxMatch: true,
			tolerance:   2,
		},
		// 4. Relative duration seconds
		{
			name:        "relative duration seconds 30s",
			input:       "30s",
			wantApprox:  now - 30,
			approxMatch: true,
			tolerance:   2,
		},
		// 5. Absolute date
		{
			name:       "absolute date 2026-04-01",
			input:      "2026-04-01",
			wantExact:  time.Date(2026, 4, 1, 0, 0, 0, 0, time.Local).Unix(),
			exactMatch: true,
		},
		// 6. Absolute datetime
		{
			name:       "absolute datetime 2026-04-01 10:00:00",
			input:      "2026-04-01 10:00:00",
			wantExact:  time.Date(2026, 4, 1, 10, 0, 0, 0, time.Local).Unix(),
			exactMatch: true,
		},
		// 7. Unix timestamp
		{
			name:       "unix timestamp 1712000000",
			input:      "1712000000",
			wantExact:  1712000000,
			exactMatch: true,
		},
		// 8. "now" keyword
		{
			name:        "now keyword",
			input:       "now",
			wantApprox:  now,
			approxMatch: true,
			tolerance:   2,
		},
		// 9. Empty string
		{
			name:        "empty string",
			input:       "",
			wantApprox:  now,
			approxMatch: true,
			tolerance:   2,
		},
		// 10. Invalid string
		{
			name:    "invalid string garbage",
			input:   "garbage",
			wantErr: true,
		},
		// 11. Invalid string 2
		{
			name:    "invalid string abc123",
			input:   "abc123",
			wantErr: true,
		},
		// 12. Small number (not a valid timestamp)
		{
			name:    "small number 999 not timestamp",
			input:   "999",
			wantErr: true,
		},
		// 13. Whitespace trimmed
		{
			name:        "whitespace trimmed around 24h",
			input:       "  24h  ",
			wantApprox:  now - int64(24*time.Hour/time.Second),
			approxMatch: true,
			tolerance:   2,
		},
		// 14. Negative duration rejected
		{
			name:    "negative duration -5m rejected",
			input:   "-5m",
			wantErr: true,
		},
		// 15. Boundary timestamp 1000000000 (code checks ts > 1000000000, not >=)
		{
			name:    "boundary timestamp 1000000000 rejected",
			input:   "1000000000",
			wantErr: true,
		},
		// 16. Boundary timestamp 1000000001
		{
			name:       "boundary timestamp 1000000001 accepted",
			input:      "1000000001",
			wantExact:  1000000001,
			exactMatch: true,
		},
		// 17. Future duration
		{
			name:        "future duration +24h",
			input:       "+24h",
			wantApprox:  now + int64(24*time.Hour/time.Second),
			approxMatch: true,
			tolerance:   2,
		},
		// 18. Future day shorthand
		{
			name:        "future day shorthand +7d",
			input:       "+7d",
			wantApprox:  now + int64(7*24*time.Hour/time.Second),
			approxMatch: true,
			tolerance:   2,
		},
		// 19. Past day shorthand
		{
			name:        "day shorthand 7d",
			input:       "7d",
			wantApprox:  now - int64(7*24*time.Hour/time.Second),
			approxMatch: true,
			tolerance:   2,
		},
		// 20. Invalid future duration
		{
			name:    "invalid future duration +garbage",
			input:   "+garbage",
			wantErr: true,
		},
		// 21. RFC3339 with +08:00 offset — the format the SDK emits and the
		// agent round-trips back as --since/--until (the bug this fixes).
		{
			name:       "rfc3339 offset 2026-05-29T00:00:00+08:00",
			input:      "2026-05-29T00:00:00+08:00",
			wantExact:  time.Date(2026, 5, 29, 0, 0, 0, 0, time.FixedZone("", 8*3600)).Unix(),
			exactMatch: true,
		},
		// 22. RFC3339 with "Z" (UTC)
		{
			name:       "rfc3339 utc 2026-05-29T00:00:00Z",
			input:      "2026-05-29T00:00:00Z",
			wantExact:  time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC).Unix(),
			exactMatch: true,
		},
		// 23. RFC3339Nano with fractional seconds + offset
		{
			name:       "rfc3339nano 2026-05-29T00:00:00.5+08:00",
			input:      "2026-05-29T00:00:00.5+08:00",
			wantExact:  time.Date(2026, 5, 29, 0, 0, 0, 0, time.FixedZone("", 8*3600)).Unix(),
			exactMatch: true,
		},
		// 24. "T"-separated datetime without timezone → local time
		{
			name:       "datetime T-separated no tz 2026-05-29T14:00:00",
			input:      "2026-05-29T14:00:00",
			wantExact:  time.Date(2026, 5, 29, 14, 0, 0, 0, time.Local).Unix(),
			exactMatch: true,
		},
		// 25. Unix timestamp in milliseconds (13 digits) → divided down to seconds
		{
			name:       "unix milliseconds 1712000000000",
			input:      "1712000000000",
			wantExact:  1712000000,
			exactMatch: true,
		},
		// 26. Boundary at the seconds/milliseconds threshold: just below is
		// still treated as seconds, however implausible a date that is.
		{
			name:       "boundary below ms threshold treated as seconds",
			input:      "99999999999",
			wantExact:  99999999999,
			exactMatch: true,
		},
		// 27. Boundary at the seconds/milliseconds threshold: at or above is
		// treated as milliseconds.
		{
			name:       "boundary at ms threshold treated as milliseconds",
			input:      "100000000000",
			wantExact:  100000000000 / 1000,
			exactMatch: true,
		},
		// 28. UTC alignment suffix /h and /d
		{
			name:       "utc hour alignment on rfc3339",
			input:      "2026-05-29T14:37:42Z/h",
			wantExact:  time.Date(2026, 5, 29, 14, 0, 0, 0, time.UTC).Unix(),
			exactMatch: true,
		},
		{
			name:       "utc day alignment on rfc3339",
			input:      "2026-05-29T14:37:42Z/d",
			wantExact:  time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC).Unix(),
			exactMatch: true,
		},
		{
			name:       "now aligned to utc hour",
			input:      "now/h",
			wantExact:  time.Unix(now, 0).UTC().Truncate(time.Hour).Unix(),
			exactMatch: true,
		},
		{
			name:       "24h ago aligned to utc hour",
			input:      "24h/h",
			wantExact:  time.Unix(now, 0).Add(-24 * time.Hour).UTC().Truncate(time.Hour).Unix(),
			exactMatch: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Parse(tc.input)

			if tc.wantErr {
				if err == nil {
					t.Fatalf("Parse(%q) expected error, got %d", tc.input, got)
				}
				return
			}

			if err != nil {
				t.Fatalf("Parse(%q) unexpected error: %v", tc.input, err)
			}

			if tc.exactMatch {
				if got != tc.wantExact {
					t.Errorf("Parse(%q) = %d, want exactly %d", tc.input, got, tc.wantExact)
				}
			}

			if tc.approxMatch {
				diff := int64(math.Abs(float64(got - tc.wantApprox)))
				if diff > tc.tolerance {
					t.Errorf("Parse(%q) = %d, want approximately %d (tolerance %ds, actual diff %ds)",
						tc.input, got, tc.wantApprox, tc.tolerance, diff)
				}
			}
		})
	}
}

// TestLookback: only past-relative durations are lookbacks; "+" future
// offsets (which Atoi-based day expansion would otherwise accept), "now",
// dates and unix timestamps are not.
func TestLookback(t *testing.T) {
	cases := map[string]struct {
		want time.Duration
		ok   bool
	}{
		"24h":        {24 * time.Hour, true},
		"30d":        {30 * 24 * time.Hour, true},
		" 90m ":      {90 * time.Minute, true},
		"now":        {0, false},
		"+1d":        {0, false},
		"+24h":       {0, false},
		"2026-04-01": {0, false},
		"1712000000": {0, false},
	}
	for in, tc := range cases {
		got, ok := Lookback(in)
		if got != tc.want || ok != tc.ok {
			t.Errorf("Lookback(%q) = %v, %v; want %v, %v", in, got, ok, tc.want, tc.ok)
		}
	}
}
