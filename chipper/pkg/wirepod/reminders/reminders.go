package reminders

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

const (
	repeatInterval = 5 * time.Minute
	giveUpAfter    = 30 * time.Minute
	tickInterval   = 15 * time.Second
)

// Speak is assigned by the ttr package (to KGSim) to avoid an import cycle.
var Speak func(esn, text string) error

type Reminder struct {
	ID       int       `json:"id"`
	ESN      string    `json:"esn"`
	Text     string    `json:"text"` // message to speak; empty for alarms
	FireAt   time.Time `json:"fireAt"`
	NextFire time.Time `json:"nextFire"` // when to speak next (repeat logic)
	IsAlarm  bool      `json:"isAlarm"`
	IsTimer  bool      `json:"isTimer"`
	Recur    string    `json:"recur,omitempty"` // "daily", "weekdays", "weekends", or 3-letter day
	Done     bool      `json:"done"`
}

var (
	mu         sync.Mutex
	reminders  []Reminder
	loaded     bool
	startOnce  sync.Once
	nextID     int = 1 // ids are 1-based so 0 stays an "unset" sentinel over HTTP
	missedDone bool
)

func load() {
	if loaded {
		return
	}
	loaded = true
	b, err := os.ReadFile(vars.RemindersPath)
	if err != nil {
		return
	}
	if err := json.Unmarshal(b, &reminders); err != nil {
		logger.Println("Reminders: failed to load " + err.Error())
		return
	}
	for _, r := range reminders {
		if r.ID+1 > nextID {
			nextID = r.ID + 1
		}
	}
	logger.Println("Reminders: loaded " + fmt.Sprint(len(reminders)) + " reminders")
}

func save() {
	b, _ := json.Marshal(reminders)
	vars.WriteFileAtomic(vars.RemindersPath, b, 0600)
}

func pending() []Reminder {
	var out []Reminder
	for _, r := range reminders {
		if !r.Done {
			out = append(out, r)
		}
	}
	return out
}

// canonicalPending returns this robot's pending reminders ordered by when they
// next fire. This one ordering is what "what are my reminders" reads out, what
// the web UI lists, and what "cancel the third one" counts against — so an
// index always means the same thing. The caller must hold mu.
func canonicalPending(esn string) []Reminder {
	var out []Reminder
	for _, r := range reminders {
		if r.Done || (esn != "" && r.ESN != esn) {
			continue
		}
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].NextFire.Before(out[j].NextFire) })
	return out
}

func speak(esn, text string) {
	logger.Println("Reminders [" + time.Now().Format("15:04:05") + "]: speaking to " + esn + ": " + text)
	if Speak != nil {
		if err := Speak(esn, text); err != nil {
			logger.Println("Reminders: speak error: " + err.Error())
		}
	}
}

func fireMessage(r Reminder) string {
	if r.IsTimer {
		return "Your timer is up!"
	}
	// Only real alarms get wake-up wording. A reminder created without a
	// message ("remind me in 5 minutes") used to fall through to the alarm
	// branch because it stores an empty Text, which made it announce as an
	// alarm and be listed as one — indistinguishable from, and un-cancellable
	// alongside, the user's actual alarms.
	if r.IsAlarm {
		return "Wake up! It's " + time.Now().Format("3:04 pm") + "."
	}
	if r.Text == "" {
		return "Here's your reminder."
	}
	return "Reminder: " + r.Text
}

// Start begins the scheduler. Safe to call multiple times.
func Start() {
	startOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(tickInterval)
			for range ticker.C {
				processDue()
			}
		}()
		logger.Println("Reminders: scheduler started")
	})
}

func processDue() {
	mu.Lock()
	defer mu.Unlock()
	load()
	now := time.Now()

	// announce missed reminders once after boot, then resume their repeat cycle
	if !missedDone {
		missedDone = true
		for i := range reminders {
			r := &reminders[i]
			if r.Done || r.FireAt.After(now) {
				continue
			}
			if r.Recur != "" {
				// silently reschedule; don't nag about occurrences missed while off
				logger.Println("Reminders: rescheduling missed recurring alarm for " + r.ESN)
				next := NextRecur(now, r.FireAt.Hour(), r.FireAt.Minute(), r.Recur)
				r.FireAt, r.NextFire = next, next
				continue
			}
			logger.Println("Reminders: missed reminder for " + r.ESN + ", announcing")
			speak(r.ESN, "I owe you a reminder: "+fireMessage(*r))
			if r.IsTimer {
				r.Done = true
				continue
			}
			r.NextFire = now.Add(repeatInterval)
		}
	}

	for i := range reminders {
		r := &reminders[i]
		if r.Done || now.Before(r.NextFire) {
			continue
		}
		if now.After(r.FireAt.Add(giveUpAfter)) && r.Recur == "" {
			// gave up waiting for acknowledgment (never for recurring alarms)
			r.Done = true
			continue
		}

		speak(r.ESN, fireMessage(*r))
		if r.IsTimer {
			// timers announce once and are finished; no repeat nagging
			r.Done = true
			continue
		}
		if r.Recur != "" {
			// recurring alarms reschedule into the next matching occurrence,
			// never leaving the schedule in the past (e.g. after a long sleep)
			base := r.FireAt
			if base.Before(now) {
				base = now
			}
			next := NextRecur(base, r.FireAt.Hour(), r.FireAt.Minute(), r.Recur)
			r.FireAt, r.NextFire = next, next
			continue
		}
		r.NextFire = now.Add(repeatInterval)
	}
	// prune finished reminders so the file doesn't grow forever
	kept := reminders[:0]
	for _, r := range reminders {
		if !r.Done {
			kept = append(kept, r)
		}
	}
	reminders = kept
	save()
}

func add(esn, text string, fireAt time.Time, isAlarm, isTimer bool) {
	mu.Lock()
	defer mu.Unlock()
	load()
	addLocked(Reminder{
		ID:       nextID,
		ESN:      esn,
		Text:     text,
		FireAt:   fireAt,
		NextFire: fireAt,
		IsAlarm:  isAlarm,
		IsTimer:  isTimer,
	})
}

// addLocked appends a reminder; the caller must hold mu and have called load().
func addLocked(r Reminder) {
	nextID = r.ID + 1
	reminders = append(reminders, r)
	save()
}

// describeReminder renders one pending reminder as speakable text, e.g.
// "take my meds at 7:00 pm" or "every weekday alarm at 7:00 am".
func describeReminder(r Reminder) string {
	switch {
	case r.Recur != "":
		return RecurPhrase(r.Recur) + " alarm at " + r.FireAt.Format("3:04 pm")
	case r.IsTimer:
		return "timer at " + r.FireAt.Format("3:04 pm")
	case r.IsAlarm:
		return "alarm at " + r.FireAt.Format("3:04 pm")
	case r.Text == "":
		return "reminder at " + r.FireAt.Format("3:04 pm")
	default:
		return r.Text + " at " + r.FireAt.Format("3:04 pm")
	}
}

// matchCancel reports whether a pending reminder satisfies every selector in
// sel (AND semantics). Selectors left at their zero value match anything.
func matchCancel(r Reminder, sel cancelSelectors) bool {
	if sel.kind != "" && kindOf(r) != sel.kind {
		return false
	}
	if sel.recur != "" && r.Recur != sel.recur {
		return false
	}
	if sel.hour >= 0 {
		if r.FireAt.Hour() != sel.hour {
			return false
		}
		if sel.minute >= 0 && r.FireAt.Minute() != sel.minute {
			return false
		}
	}
	if sel.about != "" && !aboutMatches(r.Text, sel.about) {
		return false
	}
	return true
}

// ordinalWord spells a 1-based position the way "cancel the second one" says it.
func ordinalWord(n int) string {
	for w, i := range ordinalWords {
		if i == n {
			return w
		}
	}
	return strconv.Itoa(n)
}

// resolveCancel turns a cancellation phrase into an action and returns exactly
// what to speak about it. Reading, deciding and writing happen inside one lock,
// so the pending list cannot change between choosing a target and removing it.
//
// Deliberately selective: there is no "cancel everything" path here (that was
// removed in f0a0ca1 because it destroyed unrelated reminders). The web UI's
// explicit, confirmed bulk button is the only bulk action — see CancelAll.
func resolveCancel(esn, text string) string {
	sel, ok := parseCancelSelectors(text)

	mu.Lock()
	defer mu.Unlock()
	load()
	list := canonicalPending(esn)

	// Positional cancel: "cancel the third reminder", "cancel number 2",
	// "cancel the last one". The position is counted among whatever else the
	// phrase named ("the third alarm" counts alarms, not list slots), so it can
	// never remove a different kind than the one that was asked for.
	if ok && sel.ordinal != 0 {
		candidates := list
		if sel.kind != "" || sel.about != "" || sel.hour >= 0 || sel.recur != "" {
			candidates = nil
			for _, r := range list {
				if matchCancel(r, sel) {
					candidates = append(candidates, r)
				}
			}
		}
		idx := sel.ordinal - 1
		if sel.ordinal == ordinalLast {
			idx = len(candidates) - 1
		}
		if len(candidates) == 0 {
			return "I couldn't find a pending reminder matching that."
		}
		if idx >= len(candidates) {
			return "There is no number " + strconv.Itoa(sel.ordinal) + " — I only have " +
				strconv.Itoa(len(candidates)) + "."
		}
		target := candidates[idx]
		removePending(target)
		return "Done, I cancelled " + describeReminder(target) + "."
	}

	if ok {
		var kept, matched []Reminder
		for _, r := range list {
			if matchCancel(r, sel) {
				matched = append(matched, r)
				continue
			}
			kept = append(kept, r)
		}
		if len(matched) == 0 {
			return "I couldn't find a pending reminder matching that."
		}
		// Mixed-kind matches are the one case where naming a selector still
		// leaves the user guessing; ask for a number instead of wiping several
		// unrelated things. Asking is actionable now that positions work.
		if len(matched) > 1 && spansKinds(matched) {
			return "Those match more than one thing, so tell me which: " +
				"say a number, like cancel the second one."
		}
		reminders = kept
		save()
		if len(matched) == 1 {
			return "Done, I cancelled " + describeReminder(matched[0]) + "."
		}
		// Name what was actually removed: the phrase may not have used a kind
		// word at all ("cancel at 7"), so sel.kind can be empty here.
		return "Done, I cancelled " + strconv.Itoa(len(matched)) +
			" " + kindPlural(kindOf(matched[0])) + "."
	}

	// Nothing was named (no content, time, recurrence or position). The one
	// inference that cannot destroy anything unrelated is a single pending item:
	// there is nothing else it could mean. Recurring alarms are excluded — they
	// are the sticky class (they never give up and survive casual remarks), so an
	// unnamed phrase must not retire one. Naming a kind among several pending
	// items is deliberately NOT enough (f0a0ca1): it gets guidance that now
	// teaches the positional form instead.
	if len(list) == 1 && list[0].Recur == "" {
		target := list[0]
		removePending(target)
		return "Done, I cancelled " + describeReminder(target) + "."
	}
	return ambiguousReply()
}

// kindPlural names a kind the way a cancellation confirmation should: the
// selector vocabulary ("reminder") is not always the spoken noun.
func kindPlural(kind string) string {
	switch kind {
	case "alarm":
		return "alarms"
	case "timer":
		return "timers"
	default:
		return "reminders"
	}
}

// spansKinds reports whether a set of matched reminders mixes kinds, which is
// what makes a bulk removal unsafe to do on a guess. Callers must pass a
// non-empty slice.
func spansKinds(matched []Reminder) bool {
	first := kindOf(matched[0])
	for _, r := range matched[1:] {
		if kindOf(r) != first {
			return true
		}
	}
	return false
}

// removePending drops one reminder from the store. The caller must hold mu and
// have called load().
func removePending(target Reminder) {
	kept := reminders[:0]
	for _, r := range reminders {
		if r.ID == target.ID && r.ESN == target.ESN {
			continue
		}
		kept = append(kept, r)
	}
	reminders = kept
	save()
}

// ambiguousReply asks for a positional target when nothing unambiguous can be
// inferred from the phrase.
func ambiguousReply() string {
	return "Tell me which one to cancel by its number, like: cancel the second " +
		"one, or name it — cancel the alarm at seven, or the reminder about " +
		"the dentist."
}

func listText(esn string) string {
	mu.Lock()
	defer mu.Unlock()
	load()
	list := canonicalPending(esn)
	if len(list) == 0 {
		return "You have no reminders."
	}
	// Numbered, so a following "cancel the second one" refers to exactly what
	// was just read out.
	parts := make([]string, 0, len(list))
	for i, r := range list {
		parts = append(parts, "number "+ordinalWord(i+1)+", "+describeReminder(r))
	}
	return "You have " + strconv.Itoa(len(list)) + " pending: " + strings.Join(parts, "; and ") + "."
}

// SummaryFor returns a speakable summary of an ESN's pending reminders.
// Used by the assistant package's good-morning routine.
func SummaryFor(esn string) string {
	return listText(esn)
}

// Item is the wire view of one pending reminder, used by the local web UI.
type Item struct {
	ID       int       `json:"id"`
	ESN      string    `json:"esn"`
	Text     string    `json:"text"`
	IsAlarm  bool      `json:"isAlarm"`
	IsTimer  bool      `json:"isTimer"`
	Recur    string    `json:"recur,omitempty"`
	NextFire time.Time `json:"nextFire"`
	Summary  string    `json:"summary"`
}

// ListItems returns every pending reminder in the canonical order (the same one
// "what are my reminders" speaks and "cancel the third one" counts against).
// It copies out under the lock so HTTP handlers never hold it across I/O.
func ListItems() []Item {
	mu.Lock()
	defer mu.Unlock()
	load()
	list := canonicalPending("")
	items := make([]Item, 0, len(list))
	for _, r := range list {
		items = append(items, Item{
			ID:       r.ID,
			ESN:      r.ESN,
			Text:     r.Text,
			IsAlarm:  r.IsAlarm,
			IsTimer:  r.IsTimer,
			Recur:    r.Recur,
			NextFire: r.NextFire,
			Summary:  describeReminder(r),
		})
	}
	return items
}

// CancelByID removes exactly one pending reminder by its stored id and returns
// its description, reporting false when no such item is pending. This is the
// web UI's per-row action; the voice path stays selective (see resolveCancel).
func CancelByID(id int) (string, bool) {
	mu.Lock()
	defer mu.Unlock()
	load()
	for _, r := range reminders {
		if r.Done || r.ID != id {
			continue
		}
		removePending(r)
		return describeReminder(r), true
	}
	return "", false
}

// CancelAll removes every pending reminder and returns how many went. It exists
// solely for the web UI's explicitly confirmed bulk button: f0a0ca1 removed bulk
// cancels from the voice path because casual speech could destroy unrelated
// reminders, a risk a deliberate click on a LAN-only page does not carry.
func CancelAll() int {
	mu.Lock()
	defer mu.Unlock()
	load()
	n := 0
	for _, r := range reminders {
		if !r.Done {
			n++
		}
	}
	reminders = nil
	if n > 0 {
		save()
	}
	return n
}

// HandleText checks whether the transcribed text is a reminder-related
// command. Returns true if it handled the phrase (and spoke to the robot).
func HandleText(esn, text string) bool {
	t := strings.ToLower(strings.TrimSpace(text))
	t = strings.TrimRight(t, ".!?")
	if t == "" {
		return false
	}

	// Selective cancellation only. The old bulk wipes ("cancel my reminders"
	// removing everything, and casual acks like "thanks" cancelling all
	// pending one-shots) were removed: they could destroy unrelated
	// reminders. A cancellation names its target — message content, fire time,
	// recurrence, position on the list, or kind — and an unnamed one gets
	// guidance that teaches those forms.
	if cancelTriggerRe.MatchString(t) {
		speak(esn, resolveCancel(esn, t))
		return true
	}

	if t == "what are my reminders" || t == "list my reminders" || t == "list reminders" {
		speak(esn, listText(esn))
		return true
	}

	isTimer := strings.Contains(t, "timer for") ||
		strings.HasPrefix(t, "set a timer") || strings.HasPrefix(t, "start a timer") ||
		strings.HasPrefix(t, "create a timer")
	if isTimer {
		now := time.Now()
		fireAt, ok := ParseWhen(t, now)
		if !ok {
			speak(esn, "I couldn't understand that timer. Try: set a timer for 10 minutes.")
			return true
		}
		add(esn, "", fireAt, false, true)
		speak(esn, "Got it, your timer goes off at "+fireAt.Format("3:04 pm")+".")
		return true
	}

	isAlarm := strings.HasPrefix(t, "wake me up") || strings.HasPrefix(t, "set an alarm") || strings.HasPrefix(t, "alarm")
	isReminder := strings.Contains(t, "remind me")
	if !isAlarm && !isReminder {
		return false
	}

	// recurring alarms: "wake me up every weekday at 7"
	if isAlarm && strings.Contains(t, "every") {
		recur, hour, minute, ok := ParseRecurringAlarm(t)
		if !ok {
			speak(esn, "I couldn't understand that recurring alarm. Try: wake me up every weekday at 7.")
			return true
		}
		now := time.Now()
		fireAt := NextRecur(now, hour, minute, recur)
		mu.Lock()
		load()
		addLocked(Reminder{
			ID:       nextID,
			ESN:      esn,
			FireAt:   fireAt,
			NextFire: fireAt,
			IsAlarm:  true,
			Recur:    recur,
		})
		mu.Unlock()
		speak(esn, "Got it, I'll wake you "+RecurPhrase(recur)+" at "+fireAt.Format("3:04 pm")+".")
		return true
	}

	now := time.Now()
	fireAt, ok := ParseWhen(t, now)
	if !ok {
		speak(esn, "I couldn't understand that time. Try something like at 7, or in 20 minutes.")
		return true
	}
	msg := ExtractMessage(t)
	add(esn, msg, fireAt, isAlarm, false)

	speak(esn, "Got it, I'll "+map[bool]string{true: "wake you", false: "remind you"}[isAlarm]+" at "+fireAt.Format("3:04 pm")+".")
	return true
}
