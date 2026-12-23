package memoryverse

import (
	"errors"
	"sync"
	"testing"
	"time"
)

func readableLibrary() []Verse {
	return []Verse{
		testVerse("psalm-27-14", "Psalm 27:14", "Wait for the LORD; be strong...", "hope", "courage"),
		testVerse("romans-8-28", "Romans 8:28", "And we know that all things work together...", "hope"),
		testVerse("john-3-16", "John 3:16", "For God so loved the world...", "love", "salvation"),
		testVerse("psalm-23-1", "Psalm 23:1", "The LORD is my shepherd; I shall not want.", "peace"),
	}
}

func TestReserve_NoSameDayRepeat(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)

	seen := map[string]bool{}
	for i := 0; i < len(readableLibrary()); i++ {
		v, res, err := ReserveNext("", now())
		if err != nil {
			t.Fatalf("reserve %d: %v", i, err)
		}
		if seen[v.ID] {
			t.Fatalf("verse %s selected twice on the same day", v.ID)
		}
		seen[v.ID] = true
		if err := Commit(res, "esn-1", now()); err != nil {
			t.Fatalf("commit: %v", err)
		}
	}
	// everything readable has been read today
	_, _, err := ReserveNext("", now())
	var se *SelectError
	if !errors.As(err, &se) || se.Kind != KindAllReadToday {
		t.Fatalf("expected KindAllReadToday, got %v", err)
	}
}

func TestReserve_CategoryExhaustion(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)

	// hope has exactly two verses in the test library
	for i := 0; i < 2; i++ {
		v, res, err := ReserveNext("hope", now())
		if err != nil {
			t.Fatalf("reserve hope %d: %v", i, err)
		}
		if !v.HasTag("hope") {
			t.Fatalf("selected %s lacks the hope tag", v.ID)
		}
		if err := Commit(res, "esn-1", now()); err != nil {
			t.Fatalf("commit: %v", err)
		}
	}
	_, _, err := ReserveNext("hope", now())
	var se *SelectError
	if !errors.As(err, &se) || se.Kind != KindExhausted || se.Tag != "hope" {
		t.Fatalf("expected exhausted hope, got %v", err)
	}
	// other categories are unaffected
	if _, _, err := ReserveNext("love", now()); err != nil {
		t.Fatalf("love should still be available: %v", err)
	}
}

func TestReserve_NoCategoryVerses(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)
	_, _, err := ReserveNext("zeal", now())
	var se *SelectError
	if !errors.As(err, &se) || se.Kind != KindNoCategory {
		t.Fatalf("expected KindNoCategory, got %v", err)
	}
}

func TestReserve_NoTextInLibrary(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	// A library where no verse has text yet (e.g. before a corpus import).
	replaceLibrary(t,
		testVerse("a-1", "Psalm 27:14", "", "hope"),
		testVerse("b-2", "Romans 8:28", "", "hope"),
	)
	_, _, err := ReserveNext("", now())
	var se *SelectError
	if !errors.As(err, &se) || se.Kind != KindNoText {
		t.Fatalf("expected KindNoText for a library without verse text, got %v", err)
	}
}

func TestReserve_UnreadableVersesSkipped(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t,
		testVerse("a-1", "A 1:1", "", "hope"),           // no text
		testVerse("b-2", "B 2:2", "   ", "hope"),        // whitespace text
		testVerse("c-3", "C 3:3", "Real text.", "hope"), // the only readable one
	)
	v, _, err := ReserveNext("hope", now())
	if err != nil || v.ID != "c-3" {
		t.Fatalf("expected c-3, got %+v err=%v", v, err)
	}
}

func TestReserve_ConcurrentRequestsGetDistinctVerses(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	verses := readableLibrary()
	replaceLibrary(t, verses...)

	const goroutines = 32
	var wg sync.WaitGroup
	var mu sync.Mutex
	picked := map[string]int{}
	errs := 0
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, res, err := ReserveNext("", now())
			if err != nil {
				mu.Lock()
				errs++
				mu.Unlock()
				return
			}
			mu.Lock()
			picked[v.ID]++
			mu.Unlock()
			if err := Commit(res, "esn-1", now()); err != nil {
				t.Errorf("commit: %v", err)
			}
		}()
	}
	wg.Wait()

	// Exactly one request per verse can succeed; the rest must be told the
	// day is exhausted rather than double-booking a verse.
	if errs != goroutines-len(verses) {
		t.Errorf("%d requests failed, want %d (one per verse beyond the library size)", errs, goroutines-len(verses))
	}
	if len(picked) != len(verses) {
		t.Errorf("picked %d distinct verses, want %d: %v", len(picked), len(verses), picked)
	}
	for id, n := range picked {
		if n != 1 {
			t.Errorf("verse %s reserved %d times; reservations must be unique per day", id, n)
		}
	}
	// all committed: nothing left today
	if _, _, err := ReserveNext("", now()); err == nil {
		t.Error("expected exhaustion after all verses committed")
	}
}

func TestReserve_FailedSpeechReleasesReservation(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, testVerse("solo-1", "Solo 1:1", "Only verse.", "hope"))

	v, res, err := ReserveNext("hope", now())
	if err != nil || v.ID != "solo-1" {
		t.Fatalf("reserve: %+v %v", v, err)
	}
	if len(activeReservations()) != 1 {
		t.Fatal("reservation should be active")
	}
	// simulate speech failure: release, record nothing
	Release(res)
	if len(activeReservations()) != 0 {
		t.Fatal("reservation should be released")
	}
	readings := readingsForDay(dayKey(now()))
	if len(readings) != 0 {
		t.Fatalf("no reading should be recorded after failed speech, got %d", len(readings))
	}
	// the verse is selectable again
	v2, _, err := ReserveNext("hope", now())
	if err != nil || v2.ID != "solo-1" {
		t.Fatalf("verse should be available after release: %+v %v", v2, err)
	}
}

func TestReserve_ReservationExpires(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, testVerse("solo-1", "Solo 1:1", "Only verse.", "hope"))

	_, res, err := ReserveNext("hope", now())
	if err != nil {
		t.Fatal(err)
	}
	// crash simulation: process never commits or releases; after the TTL the
	// reservation must expire so the verse is not locked out all day.
	later := now().Add(reservationTTL + time.Minute)
	v, _, err := ReserveNext("hope", later)
	if err != nil {
		t.Fatalf("expired reservation should free the verse: %v", err)
	}
	if v.ID != "solo-1" {
		t.Fatalf("expected solo-1 again, got %s", v.ID)
	}
	_ = res
}

func TestCommit_SnapshotsReferenceAndText(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, testVerse("psalm-119-114", "Psalm 119:114", "Your word I have treasured.", "hope"))

	_, res, err := ReserveNext("hope", now())
	if err != nil {
		t.Fatal(err)
	}
	if err := Commit(res, "esn-9", now()); err != nil {
		t.Fatal(err)
	}
	// later library edit must not corrupt recall
	replaceLibrary(t, testVerse("psalm-119-114", "Psalm 119:114", "EDITED TEXT", "hope", "faith"))
	readings := readingsForDay(dayKey(now()))
	if len(readings) != 1 {
		t.Fatalf("want 1 reading, got %d", len(readings))
	}
	if readings[0].Text != "Your word I have treasured." {
		t.Errorf("reading text should be the read-time snapshot, got %q", readings[0].Text)
	}
	if readings[0].Reference != "Psalm 119:114" {
		t.Errorf("reading reference snapshot wrong: %q", readings[0].Reference)
	}
	if readings[0].ESN != "esn-9" {
		t.Errorf("esn not recorded: %q", readings[0].ESN)
	}
}
