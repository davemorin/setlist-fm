package cli

import (
	"testing"
	"time"
)

func TestParseSetlistDate(t *testing.T) {
	tests := []struct {
		input string
		want  time.Time
		zero  bool
	}{
		{"15-01-2024", time.Date(2024, 1, 15, 0, 0, 0, 0, time.UTC), false},
		{"01-12-2023", time.Date(2023, 12, 1, 0, 0, 0, 0, time.UTC), false},
		{"28-02-2020", time.Date(2020, 2, 28, 0, 0, 0, 0, time.UTC), false},
		{"", time.Time{}, true},
		{"2024-01-15", time.Time{}, true}, // wrong format
		{"garbage", time.Time{}, true},
	}
	for _, tt := range tests {
		got := parseSetlistDate(tt.input)
		if tt.zero {
			if !got.IsZero() {
				t.Errorf("parseSetlistDate(%q) = %v, want zero", tt.input, got)
			}
			continue
		}
		if !got.Equal(tt.want) {
			t.Errorf("parseSetlistDate(%q) = %v, want %v", tt.input, got, tt.want)
		}
	}
}

// TestParseSetlistDate_ChronologicalComparison verifies that parsed dates
// compare correctly — the root cause of the predict and song-stats bugs
// was string comparison of dd-MM-yyyy instead of parsed date comparison.
func TestParseSetlistDate_ChronologicalComparison(t *testing.T) {
	// These sort wrong lexicographically: "01-12-2023" < "15-01-2024"
	// because "0" < "1", but Dec 2023 is BEFORE Jan 2024.
	dec2023 := parseSetlistDate("01-12-2023")
	jan2024 := parseSetlistDate("15-01-2024")

	if !dec2023.Before(jan2024) {
		t.Errorf("expected Dec 2023 before Jan 2024")
	}

	// "31-08-2022" vs "31-12-2015" — Aug 2022 is after Dec 2015
	// but string comparison says "31-08-2022" < "31-12-2015" because "0" < "1" at position 3
	aug2022 := parseSetlistDate("31-08-2022")
	dec2015 := parseSetlistDate("31-12-2015")

	if !aug2022.After(dec2015) {
		t.Errorf("expected Aug 2022 after Dec 2015")
	}
}
