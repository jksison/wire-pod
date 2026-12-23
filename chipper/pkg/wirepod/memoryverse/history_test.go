package memoryverse

import (
	"os"
	"testing"
	"time"
)

func TestDayKey_UsesConfiguredTimezone(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)

	// 04:30 UTC on Dec 23 is still Dec 22 (23:30) in Toronto. A reading
	// committed at that instant belongs to the Toronto day, not the UTC day.
	utcInstant := time.Date(2026, time.December, 23, 4, 30, 0, 0, time.UTC)
	nowFn = func() time.Time { return utcInstant }

	v, res, err := ReserveNext("", now())
	if err != nil {
		t.Fatal(err)
	}
	if err := Commit(res, "esn-1", now()); err != nil {
		t.Fatal(err)
	}

	// Later on Dec 23 in Toronto, the reading must surface as YESTERDAY.
	nowFn = func() time.Time { return toronto(t, 2026, time.December, 23, 10, 0, 0) }
	if got := readingsForDay("2026-12-22"); len(got) != 1 || got[0].ID != v.ID {
		t.Errorf("reading should be retained for Toronto Dec 22, got %+v", got)
	}
	if got := readingsForDay("2026-12-23"); len(got) != 0 {
		t.Errorf("nothing should be recorded for Toronto Dec 23 yet, got %+v", got)
	}

	// And a request made at the UTC instant itself counts as "today" there.
	nowFn = func() time.Time { return utcInstant }
	req, ok := parseMemoryVersePhrase("what memory verse did you read today", now())
	if !ok || req.Day != "2026-12-22" {
		t.Errorf("recall at %v should target 2026-12-22, got %+v", utcInstant, req)
	}
}

func TestHistory_TimezoneFromConfig(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	t.Setenv("VERSE_TIMEZONE", "UTC")
	// With UTC configured, the same instant falls on Dec 23.
	utcInstant := time.Date(2026, time.December, 23, 4, 30, 0, 0, time.UTC)
	if got := dayKey(utcInstant); got != "2026-12-23" {
		t.Errorf("dayKey under UTC = %q, want 2026-12-23", got)
	}
	t.Setenv("VERSE_TIMEZONE", "America/Toronto")
	if got := dayKey(utcInstant); got != "2026-12-22" {
		t.Errorf("dayKey under Toronto = %q, want 2026-12-22", got)
	}
}

func TestHistory_RecallOrder(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)

	base := toronto(t, 2026, time.December, 23, 10, 0, 0)
	// Insert readings out of timestamp order; recall must still return them
	// in spoken (ReadAt) order.
	mu.Lock()
	hist.Readings = []Reading{
		{ID: "john-3-16", Reference: "John 3:16", Text: "t3", ReadAt: base.Add(5 * time.Minute), Day: "2026-12-23"},
		{ID: "psalm-23-1", Reference: "Psalm 23:1", Text: "t1", ReadAt: base.Add(1 * time.Minute), Day: "2026-12-23"},
		{ID: "romans-8-28", Reference: "Romans 8:28", Text: "t2", ReadAt: base.Add(3 * time.Minute), Day: "2026-12-23"},
	}
	mu.Unlock()

	got := readingsForDay("2026-12-23")
	if len(got) != 3 {
		t.Fatalf("want 3 readings, got %d", len(got))
	}
	want := []string{"psalm-23-1", "romans-8-28", "john-3-16"}
	for i, id := range want {
		if got[i].ID != id {
			t.Errorf("position %d = %s, want %s", i, got[i].ID, id)
		}
	}
}

func TestHistory_Retention60Days(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)

	today := toronto(t, 2026, time.December, 23, 9, 0, 0)
	// Readings on days: today, -1, -59 (kept), -60, -89 (purged).
	days := []int{0, 1, 59, 60, 89}

	// Write history directly, then verify retention on a simulated restart.
	nowFn = func() time.Time { return today }
	mu.Lock()
	hist.Readings = nil
	for _, back := range days {
		day := today.AddDate(0, 0, -back)
		hist.Readings = append(hist.Readings, Reading{
			ID: "x", Reference: "X 1:1", Text: "t",
			ReadAt: day, Day: day.Format(dayLayout),
		})
	}
	if err := saveHistoryLocked(); err != nil {
		t.Fatal(err)
	}
	mu.Unlock()

	// Force a reload (simulating restart) and purge.
	mu.Lock()
	histLoaded = false
	hist = historyFile{}
	loadHistoryLocked()
	got := map[string]bool{}
	for _, r := range hist.Readings {
		got[r.Day] = true
	}
	mu.Unlock()

	cutoff := today.AddDate(0, 0, -59).Format(dayLayout)
	for _, back := range days {
		day := today.AddDate(0, 0, -back).Format(dayLayout)
		_, want := got[day]
		if back <= 59 && !want {
			t.Errorf("day -%d (%s) should be retained", back, day)
		}
		if back > 59 && want {
			t.Errorf("day -%d (%s) should be purged (cutoff %s)", back, day, cutoff)
		}
	}
	// The verse library file must be untouched by history purging.
	if _, err := os.Stat(libraryPath()); err != nil {
		t.Errorf("library file must survive history purge: %v", err)
	}
}
