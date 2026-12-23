// Package memoryverse implements the "Memory Verse" voice feature: on
// request Vector reads a locally stored KJV Bible verse that has not been
// read on the current local calendar day, optionally filtered by category
// (praise, love, hope, faith, salvation, prayer, peace, courage, wisdom,
// service), and can recall the verses read on a recent date.
//
// Design notes / constraints:
//
//   - KJV only (public domain). Verse text is never generated or
//     paraphrased; the seeded starter library ships with KJV text for its
//     references (eBible.org eng-kjv2006 via bible.helloao.org, see
//     tools/fetch_kjv_text.py), and additional or corrected text enters the
//     library exclusively through validated corpus imports (see import.go).
//   - Speech semantics: Speak is assigned by the ttr package to KGSim,
//     which returns an error only when the robot connection cannot be
//     established; once dispatched, KGSim queues the utterance and returns
//     nil immediately. A verse is therefore recorded as read when its
//     speech was successfully queued, not when playback completed —
//     mid-stream SayText failures inside KGSim are logged there but not
//     observable here. This matches how reminders/assistant treat Speak.
//   - Concurrency: a single package mutex guards the library and history
//     stores (wire-pod is a single process). Selection atomically
//     reserves a verse with a short expiry so two near-simultaneous
//     requests cannot pick the same verse; failed speech releases the
//     reservation and records nothing.
//   - Persistence follows the repository pattern: JSON files written
//     atomically via vars.WriteFileAtomic. Library and reading history
//     live in separate files; retention purging only ever touches history.
//   - No network access is required at selection or playback time.
package memoryverse

import (
	"errors"
	"strconv"
	"strings"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
)

// Speak is assigned by the ttr package (to KGSim) to avoid an import cycle.
// It returns an error only if the speech request could not be dispatched;
// a nil error means the text was queued, not that playback finished.
var Speak func(esn, text string) error

func speak(esn, text string) error {
	logger.Println("MemoryVerse: speaking to " + esn + ": " + text)
	if Speak == nil {
		logger.Println("MemoryVerse: Speak is not wired (ttr did not assign KGSim)")
		return errors.New("speech not wired")
	}
	return Speak(esn, text)
}

// HandleText routes Memory Verse phrases. Returns true if handled (and
// spoke to the robot). Phrases must contain "memory verse"/"memory verses".
func HandleText(esn, text string) bool {
	req, ok := parseMemoryVersePhrase(text, now())
	if !ok {
		return false
	}

	switch req.Kind {
	case kindFollowUp:
		mu.Lock()
		lr := lastRecall
		mu.Unlock()
		if lr == nil {
			// nothing recalled yet in this run; let other handlers try
			return false
		}
		readAloud(esn, lr.Day, lr.Label)
		return true

	case kindRecall:
		if req.Problem != "" {
			_ = speak(esn, req.Problem)
			return true
		}
		recallAndReport(esn, req.Day, req.Label)
		return true

	case kindReadAloud:
		if req.Problem != "" {
			_ = speak(esn, req.Problem)
			return true
		}
		readAloud(esn, req.Day, req.Label)
		return true

	case kindNew:
		if req.UnknownTag != "" {
			_ = speak(esn, "I don't have memory verses about "+req.UnknownTag+". I know verses about "+categoryList+".")
			return true
		}
		requestNewVerse(esn, req.Tag)
		return true
	}
	return false
}

// requestNewVerse reserves an eligible verse, speaks it, and records it as
// read only once the speech was successfully queued.
func requestNewVerse(esn, tag string) {
	verse, res, err := ReserveNext(tag, now())
	if err != nil {
		var se *SelectError
		if errors.As(err, &se) {
			_ = speak(esn, selectErrorReply(se))
			return
		}
		logger.Println("MemoryVerse: selection error: " + err.Error())
		_ = speak(esn, "Sorry, I couldn't pick a verse just now.")
		return
	}

	speech := spokenReference(verse.Reference) + ". " + verse.Text
	if err := speak(esn, speech); err != nil {
		// Speech could not be dispatched: release the reservation and
		// record nothing, so the verse stays available today.
		Release(res)
		logger.Println("MemoryVerse: speech failed, reservation released: " + err.Error())
		return
	}
	if err := Commit(res, esn, now()); err != nil {
		logger.Println("MemoryVerse: speech queued but history not saved: " + err.Error())
		return
	}
	logger.Println("MemoryVerse: queued reading of " + verse.Reference + " (queued, not playback-confirmed)")
}

func selectErrorReply(se *SelectError) string {
	switch se.Kind {
	case KindNoText:
		return "My verse library doesn't have any KJV text loaded yet. Import a KJV verse file first — the Memory Verse setup guide explains how."
	case KindNoCategory:
		if se.Tag != "" {
			return "I don't know any " + se.Tag + " memory verses in my library yet."
		}
		return "My verse library is empty."
	case KindExhausted:
		if se.Tag != "" {
			return "I've read all the " + se.Tag + " memory verses I have for today. Ask me again tomorrow for a new one."
		}
		return "I've read all the memory verses I have for today. Ask me again tomorrow for a new one."
	case KindAllReadToday:
		return "I've read all the memory verses I know for today. Ask me again tomorrow."
	}
	return "Sorry, I couldn't pick a verse just now."
}

// onPhrase renders the date part of a spoken sentence: "today" and
// "yesterday" need no preposition, named dates do ("on December 20").
func onPhrase(label string) string {
	if label == "today" || label == "yesterday" {
		return " " + label
	}
	return " on " + label
}

// recallAndReport announces how many verses were read on a day and their
// references, in the order spoken, and remembers the day so "read them"
// can follow up with the full text.
func recallAndReport(esn, day, label string) {
	readings := readingsForDay(day)
	setLastRecall(day, label, esn, readings)
	switch {
	case len(readings) == 0:
		_ = speak(esn, "I didn't read any memory verses"+onPhrase(label)+".")
	case len(readings) == 1:
		_ = speak(esn, "I read one memory verse"+onPhrase(label)+": "+spokenReference(readings[0].Reference)+". Say read it for the full text.")
	default:
		refs := make([]string, 0, len(readings))
		for _, r := range readings {
			refs = append(refs, spokenReference(r.Reference))
		}
		const maxSpoken = 8
		shown := refs
		if len(shown) > maxSpoken {
			shown = shown[:maxSpoken]
		}
		_ = speak(esn, "I read "+countWord(len(readings))+" memory verses"+onPhrase(label)+": "+joinSpoken(shown)+". Say read them for the full text.")
	}
}

// readAloud speaks the full text of every verse read on a day, in order.
func readAloud(esn, day, label string) {
	readings := readingsForDay(day)
	if len(readings) == 0 {
		_ = speak(esn, "I didn't read any memory verses"+onPhrase(label)+".")
		return
	}
	setLastRecall(day, label, esn, readings)
	parts := make([]string, 0, len(readings))
	for _, r := range readings {
		parts = append(parts, spokenReference(r.Reference)+". "+r.Text)
	}
	_ = speak(esn, strings.Join(parts, " "))
}

func setLastRecall(day, label, esn string, readings []Reading) {
	snapshot := make([]Reading, len(readings))
	copy(snapshot, readings)
	mu.Lock()
	lastRecall = &recallState{Day: day, Label: label, ESN: esn, Readings: snapshot}
	mu.Unlock()
}

var countWords = [10]string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine"}

func countWord(n int) string {
	if n >= 0 && n < len(countWords) {
		return countWords[n]
	}
	return strconv.Itoa(n)
}

// joinSpoken renders a reference list the way it should be said: "a, b, and c".
func joinSpoken(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + ", and " + items[1]
	default:
		return strings.Join(items[:len(items)-1], ", ") + ", and " + items[len(items)-1]
	}
}
