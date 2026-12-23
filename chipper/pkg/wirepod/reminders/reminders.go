package reminders

import (
	"encoding/json"
	"fmt"
	"os"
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
	nextID     int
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
		if r.ID >= nextID {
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
	if r.IsAlarm || r.Text == "" {
		return "Wake up! It's " + r.FireAt.Format("3:04 pm") + "."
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
	case r.IsAlarm || r.Text == "":
		return "alarm at " + r.FireAt.Format("3:04 pm")
	default:
		return r.Text + " at " + r.FireAt.Format("3:04 pm")
	}
}

// matchCancel reports whether a pending reminder satisfies every selector in
// sel (AND semantics). Selectors left at their zero value match anything.
func matchCancel(r Reminder, sel cancelSelectors) bool {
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

// cancelMatching removes this robot's pending reminders that match every
// selector given, and returns how many were removed plus a description of
// each (for the spoken confirmation). Selective by design: there is
// deliberately no "cancel everything" code path any more.
func cancelMatching(esn string, sel cancelSelectors) (int, []string) {
	mu.Lock()
	defer mu.Unlock()
	load()
	var kept []Reminder
	n := 0
	descs := []string{}
	for _, r := range reminders {
		if !r.Done && r.ESN == esn && matchCancel(r, sel) {
			n++
			descs = append(descs, describeReminder(r))
			continue
		}
		kept = append(kept, r)
	}
	reminders = kept
	if n > 0 {
		save()
	}
	return n, descs
}

func listText(esn string) string {
	mu.Lock()
	defer mu.Unlock()
	load()
	var parts []string
	for _, r := range reminders {
		if r.Done || (esn != "" && r.ESN != esn) {
			continue
		}
		parts = append(parts, describeReminder(r))
	}
	if len(parts) == 0 {
		return "You have no reminders."
	}
	return "You have " + strings.Join(parts, ", and ") + "."
}

// SummaryFor returns a speakable summary of an ESN's pending reminders.
// Used by the assistant package's good-morning routine.
func SummaryFor(esn string) string {
	return listText(esn)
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
	// reminders. A cancellation must now name its target — message content,
	// fire time, and/or recurrence — and an unnamed one gets guidance.
	if cancelTriggerRe.MatchString(t) {
		sel, ok := parseCancelSelectors(t)
		if !ok {
			speak(esn, "Tell me which one to cancel, like: cancel the reminder about the dentist, or cancel my seven o'clock alarm.")
			return true
		}
		n, descs := cancelMatching(esn, sel)
		switch {
		case n == 0:
			speak(esn, "I couldn't find a pending reminder matching that.")
		case n == 1:
			speak(esn, "Done, I cancelled "+descs[0]+".")
		default:
			speak(esn, "Done, I cancelled "+strconv.Itoa(n)+" reminders.")
		}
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
