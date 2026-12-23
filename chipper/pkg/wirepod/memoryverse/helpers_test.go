package memoryverse

import (
	"path/filepath"
	"testing"
	"time"
)

// resetTest isolates the package stores: temp library/history paths, fresh
// loaded state, no last recall, and a pinned clock. Every test must call it.
func resetTest(t *testing.T, nowAt time.Time) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("VERSE_LIBRARY_PATH", filepath.Join(dir, "verseLibrary.json"))
	t.Setenv("VERSE_HISTORY_PATH", filepath.Join(dir, "verseHistory.json"))
	t.Setenv("VERSE_TIMEZONE", "America/Toronto")

	mu.Lock()
	libLoaded = false
	library = nil
	histLoaded = false
	hist = historyFile{}
	lastRecall = nil
	mu.Unlock()

	origNow := nowFn
	nowFn = func() time.Time { return nowAt }
	t.Cleanup(func() { nowFn = origNow })
}

// replaceLibrary swaps in a small custom library (bypassing the seed) and
// persists it, so selection/import logic sees exactly these verses.
func replaceLibrary(t *testing.T, verses ...Verse) {
	t.Helper()
	mu.Lock()
	defer mu.Unlock()
	loadLibraryLocked() // ensure file-level state exists
	library = verses
	if err := saveLibraryLocked(); err != nil {
		t.Fatalf("replaceLibrary: %v", err)
	}
}

func testVerse(id, reference, text string, tags ...string) Verse {
	return Verse{ID: id, Reference: reference, Text: text, Tags: tags}
}

// toronto parses a wall-clock time in the default test timezone.
func toronto(t *testing.T, y int, m time.Month, d, hh, mm, ss int) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("America/Toronto")
	if err != nil {
		t.Fatal(err)
	}
	return time.Date(y, m, d, hh, mm, ss, 0, loc)
}
