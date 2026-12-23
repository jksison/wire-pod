package memoryverse

import (
	"bytes"
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

// Reading is one successful reading request. Reference and text are
// snapshotted at read time so recall stays accurate even if the library
// entry is edited or removed later.
type Reading struct {
	ID        string    `json:"id"`
	Reference string    `json:"reference"` // snapshot at read time
	Text      string    `json:"text"`      // snapshot at read time
	ReadAt    time.Time `json:"readAt"`
	Day       string    `json:"day"` // configured-timezone YYYY-MM-DD at read time
	ESN       string    `json:"esn,omitempty"`
}

// Reservation blocks a verse from being selected again while a speech
// request is in flight (reserve -> speak -> commit/release). Reservations
// expire so a crash between reserve and commit can never lock a verse out
// for the whole day.
type Reservation struct {
	ID        string    `json:"id"`
	Reference string    `json:"reference"` // snapshot for commit
	Text      string    `json:"text"`      // snapshot for commit
	Day       string    `json:"day"`
	Until     time.Time `json:"until"`
}

const (
	// retentionDays keeps today plus the previous 59 local calendar days.
	retentionDays = 60
	// reservationTTL is how long an uncommitted reservation blocks a verse.
	reservationTTL = 2 * time.Minute
	dayLayout      = "2006-01-02"
)

type historyFile struct {
	Readings     []Reading     `json:"readings"`
	Reservations []Reservation `json:"reservations"`
}

var (
	histLoaded bool
	hist       historyFile
	lastRecall *recallState // in-memory only; "read them" follow-up support
)

type recallState struct {
	Day      string
	Label    string
	ESN      string
	Readings []Reading
}

func historyPath() string {
	if p := os.Getenv("VERSE_HISTORY_PATH"); p != "" {
		return p
	}
	return vars.VerseHistoryPath
}

// dayKey renders a moment as a YYYY-MM-DD key in the configured timezone.
func dayKey(t time.Time) string {
	return t.In(zone()).Format(dayLayout)
}

// cutoffDay is the earliest local day still retained (today - 59 days).
// Sampled at local noon so DST transitions cannot shift the calendar date.
func cutoffDay(now time.Time) string {
	n := now.In(zone())
	noon := time.Date(n.Year(), n.Month(), n.Day(), 12, 0, 0, 0, n.Location())
	return noon.AddDate(0, 0, -(retentionDays - 1)).Format(dayLayout)
}

// loadHistoryLocked reads the history file and purges it to the retention
// window. Callers must hold mu.
func loadHistoryLocked() {
	if histLoaded {
		return
	}
	histLoaded = true
	b, err := os.ReadFile(historyPath())
	if err != nil {
		if !os.IsNotExist(err) {
			logger.Println("MemoryVerse: cannot read verse history: " + err.Error())
		}
		return
	}
	if len(bytes.TrimSpace(b)) == 0 {
		// empty file (pre-created by docker/entrypoint.sh): nothing read yet
		return
	}
	if err := json.Unmarshal(b, &hist); err != nil {
		logger.Println("MemoryVerse: verse history JSON is invalid, starting empty: " + err.Error())
		hist = historyFile{}
		return
	}
	purgeLocked(time.Now())
	if n := len(hist.Readings); n > 0 {
		logger.Println("MemoryVerse: loaded " + strconv.Itoa(n) + " retained readings")
	}
}

func saveHistoryLocked() error {
	b, err := json.MarshalIndent(hist, "", " ")
	if err != nil {
		return err
	}
	return vars.WriteFileAtomic(historyPath(), b, 0600)
}

// purgeLocked drops readings older than the retention window and expired or
// stale reservations. It never touches the verse library (separate file).
func purgeLocked(now time.Time) {
	cutoff := cutoffDay(now)
	kept := hist.Readings[:0]
	for _, r := range hist.Readings {
		if r.Day >= cutoff {
			kept = append(kept, r)
		}
	}
	hist.Readings = kept

	res := hist.Reservations[:0]
	today := dayKey(now)
	for _, r := range hist.Reservations {
		if r.Until.After(now) && r.Day == today {
			res = append(res, r)
		}
	}
	hist.Reservations = res
}

// readingsForDay returns the retained readings for a local day key in the
// order they were spoken.
func readingsForDay(day string) []Reading {
	mu.Lock()
	defer mu.Unlock()
	loadHistoryLocked()
	var out []Reading
	for _, r := range hist.Readings {
		if r.Day == day {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ReadAt.Before(out[j].ReadAt) })
	return out
}
