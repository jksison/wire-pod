package memoryverse

import (
	"errors"
	"math/rand"
	"sync"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
)

// Selection errors, distinguished so the spoken reply can be helpful:
// the library has no NKJV text at all, a category has no verses in the
// library, or everything eligible was already read/reserved today.
type SelectError struct {
	Kind string // KindNoText | KindNoCategory | KindExhausted | KindAllReadToday
	Tag  string
}

func (e *SelectError) Error() string {
	if e.Tag != "" {
		return e.Kind + ": " + e.Tag
	}
	return e.Kind
}

const (
	KindNoText       = "no-text"        // library has no NKJV text imported yet
	KindNoCategory   = "no-category"    // library knows no verses for the tag
	KindExhausted    = "exhausted"      // every verse of the tag was read today
	KindAllReadToday = "all-read-today" // no tag: everything readable was read today
)

var (
	// randMu guards randSrc; math/rand.Rand is not concurrency-safe.
	randMu  sync.Mutex
	randSrc = rand.New(rand.NewSource(time.Now().UnixNano()))
)

// ReserveNext picks a random verse eligible for reading today: it has NKJV
// text, matches the optional tag, has not been read on the current local
// day, and is not already reserved by an in-flight request. The chosen
// verse is reserved (with an expiry) so two near-simultaneous requests can
// never get the same verse; the caller must Commit after speech is queued
// successfully or Release if it is not.
//
// The whole check-reserve-record sequence runs under one lock, which is
// sufficient for wire-pod's single-process deployment.
func ReserveNext(tag string, now time.Time) (*Verse, *Reservation, error) {
	mu.Lock()
	defer mu.Unlock()
	loadLibraryLocked()
	loadHistoryLocked()
	purgeLocked(now)

	day := dayKey(now)
	readIDs := map[string]bool{}
	for _, r := range hist.Readings {
		if r.Day == day {
			readIDs[r.ID] = true
		}
	}
	reserved := map[string]bool{}
	for _, r := range hist.Reservations {
		reserved[r.ID] = true
	}

	var eligible []Verse
	catTotal := 0
	anyText := false
	for _, v := range library {
		if !v.Readable() {
			continue
		}
		anyText = true
		if tag != "" && !v.HasTag(tag) {
			continue
		}
		catTotal++
		if readIDs[v.ID] || reserved[v.ID] {
			continue
		}
		eligible = append(eligible, v)
	}

	if !anyText {
		return nil, nil, &SelectError{Kind: KindNoText}
	}
	if len(eligible) == 0 {
		kind := KindAllReadToday
		if tag != "" {
			kind = KindExhausted
			if catTotal == 0 {
				kind = KindNoCategory
			}
		}
		return nil, nil, &SelectError{Kind: kind, Tag: tag}
	}

	// Unbiased pick: shuffle a copy of the eligible slice, take the first.
	pick := make([]Verse, len(eligible))
	copy(pick, eligible)
	randMu.Lock()
	randSrc.Shuffle(len(pick), func(i, j int) { pick[i], pick[j] = pick[j], pick[i] })
	randMu.Unlock()

	chosen := pick[0]
	res := Reservation{
		ID:        chosen.ID,
		Reference: chosen.Reference,
		Text:      chosen.Text,
		Day:       day,
		Until:     now.Add(reservationTTL),
	}
	hist.Reservations = append(hist.Reservations, res)
	if err := saveHistoryLocked(); err != nil {
		logger.Println("MemoryVerse: cannot persist reservation: " + err.Error())
		return nil, nil, errors.New("cannot persist reservation")
	}
	out := chosen
	return &out, &res, nil
}

// Commit records a reserved verse as read (called once speech has been
// successfully queued) and clears the reservation.
func Commit(res *Reservation, esn string, now time.Time) error {
	mu.Lock()
	defer mu.Unlock()
	loadHistoryLocked()
	hist.Readings = append(hist.Readings, Reading{
		ID:        res.ID,
		Reference: res.Reference,
		Text:      res.Text,
		ReadAt:    now,
		Day:       res.Day,
		ESN:       esn,
	})
	dropReservationLocked(res.ID)
	purgeLocked(now)
	return saveHistoryLocked()
}

// Release clears a reservation without recording a reading (speech failed
// or was never attempted), freeing the verse for selection again.
func Release(res *Reservation) {
	mu.Lock()
	defer mu.Unlock()
	loadHistoryLocked()
	dropReservationLocked(res.ID)
	_ = saveHistoryLocked()
}

func dropReservationLocked(id string) {
	res := hist.Reservations[:0]
	for _, r := range hist.Reservations {
		if r.ID != id {
			res = append(res, r)
		}
	}
	hist.Reservations = res
}

// activeReservations is used by tests to inspect reservation state.
func activeReservations() []Reservation {
	mu.Lock()
	defer mu.Unlock()
	loadHistoryLocked()
	out := make([]Reservation, len(hist.Reservations))
	copy(out, hist.Reservations)
	return out
}
