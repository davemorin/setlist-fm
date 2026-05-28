package store

import (
	"fmt"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

// seedSetlists inserts setlists with the given event_date strings for a
// single artist. Returns the artist MBID used.
func seedSetlists(t *testing.T, s *Store, dates []string) string {
	t.Helper()
	mbid := "test-artist-mbid"
	for i, d := range dates {
		_, err := s.DB().Exec(
			`INSERT INTO setlists (id, artist_mbid, artist_name, venue_id, venue_name, city_name, country_code, event_date, tour_name, url, version_id, last_updated, song_count, encore_count)
			 VALUES (?, ?, 'Test Artist', 'v1', 'Venue', 'City', 'US', ?, 'Tour', '', '', '', 0, 0)`,
			fmt.Sprintf("sl-%d", i), mbid, d,
		)
		if err != nil {
			t.Fatalf("insert setlist %d: %v", i, err)
		}
	}
	return mbid
}

// TestGetArtistSetlists_DateOrder verifies that setlists are returned
// newest-first by actual calendar date, not by lexicographic sort of the
// dd-MM-yyyy string. Before the fix, "01-12-2023" sorted before
// "15-01-2024" because "0" < "1" at position 0.
func TestGetArtistSetlists_DateOrder(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "data.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	// Dates intentionally out of lexicographic order but clear calendar order.
	dates := []string{
		"15-01-2024", // Jan 15 2024 — newest
		"01-12-2023", // Dec 1 2023
		"28-02-2023", // Feb 28 2023
		"05-11-2022", // Nov 5 2022 — oldest
	}
	mbid := seedSetlists(t, s, dates)

	rows, err := s.GetArtistSetlists(mbid)
	if err != nil {
		t.Fatalf("GetArtistSetlists: %v", err)
	}
	if len(rows) != 4 {
		t.Fatalf("got %d rows, want 4", len(rows))
	}

	// Expect newest-first: Jan 2024, Dec 2023, Feb 2023, Nov 2022
	want := []string{"15-01-2024", "01-12-2023", "28-02-2023", "05-11-2022"}
	for i, w := range want {
		if rows[i].EventDate != w {
			t.Errorf("row[%d].EventDate = %q, want %q", i, rows[i].EventDate, w)
		}
	}
}

// TestGetSetlistsByArtistLimit_DateOrder verifies the LIMIT query also
// returns the most recent setlists by calendar date.
func TestGetSetlistsByArtistLimit_DateOrder(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "data.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	dates := []string{
		"30-06-2025",
		"01-01-2025",
		"15-12-2024",
		"01-03-2024",
	}
	mbid := seedSetlists(t, s, dates)

	rows, err := s.GetSetlistsByArtistLimit(mbid, 2)
	if err != nil {
		t.Fatalf("GetSetlistsByArtistLimit: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	if rows[0].EventDate != "30-06-2025" {
		t.Errorf("row[0] = %q, want 30-06-2025", rows[0].EventDate)
	}
	if rows[1].EventDate != "01-01-2025" {
		t.Errorf("row[1] = %q, want 01-01-2025", rows[1].EventDate)
	}
}

// TestGetSetlistsByTour_DateOrder verifies tour setlists are returned in
// chronological (ascending) calendar order.
func TestGetSetlistsByTour_DateOrder(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "data.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	mbid := "tour-artist"
	tourDates := []string{"25-11-2023", "03-01-2024", "15-02-2024"}
	for i, d := range tourDates {
		_, err := s.DB().Exec(
			`INSERT INTO setlists (id, artist_mbid, artist_name, venue_id, venue_name, city_name, country_code, event_date, tour_name, url, version_id, last_updated, song_count, encore_count)
			 VALUES (?, ?, 'Tour Artist', 'v1', 'Venue', 'City', 'US', ?, 'World Tour', '', '', '', 0, 0)`,
			fmt.Sprintf("tour-sl-%d", i), mbid, d,
		)
		if err != nil {
			t.Fatalf("insert: %v", err)
		}
	}

	rows, err := s.GetSetlistsByTour(mbid, "World Tour")
	if err != nil {
		t.Fatalf("GetSetlistsByTour: %v", err)
	}
	// Ascending order
	want := []string{"25-11-2023", "03-01-2024", "15-02-2024"}
	for i, w := range want {
		if rows[i].EventDate != w {
			t.Errorf("row[%d] = %q, want %q", i, rows[i].EventDate, w)
		}
	}
}

// TestGetLatestTourName_UsesNewestDate verifies the latest tour is picked
// by actual calendar date.
func TestGetLatestTourName_UsesNewestDate(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "data.db")
	s, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	mbid := "tour-latest"
	entries := []struct {
		date string
		tour string
	}{
		{"01-12-2023", "Old Tour"}, // Dec 2023
		{"15-03-2024", "New Tour"}, // Mar 2024 — newest
		{"20-01-2024", "Mid Tour"}, // Jan 2024
	}
	for i, e := range entries {
		_, err := s.DB().Exec(
			`INSERT INTO setlists (id, artist_mbid, artist_name, venue_id, venue_name, city_name, country_code, event_date, tour_name, url, version_id, last_updated, song_count, encore_count)
			 VALUES (?, ?, 'Artist', 'v1', 'Venue', 'City', 'US', ?, ?, '', '', '', 0, 0)`,
			fmt.Sprintf("lt-%d", i), mbid, e.date, e.tour,
		)
		if err != nil {
			t.Fatalf("insert: %v", err)
		}
	}

	name, err := s.GetLatestTourName(mbid)
	if err != nil {
		t.Fatalf("GetLatestTourName: %v", err)
	}
	if name != "New Tour" {
		t.Errorf("got %q, want %q", name, "New Tour")
	}
}
