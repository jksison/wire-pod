package reminders

import (
	"regexp"
	"strconv"
	"strings"
)

// cancelSelectors describes what a cancellation phrase asked to remove.
// Zero values mean "any": an empty about matches any message, hour/minute of
// -1 match any fire time, and an empty recur matches any recurrence. When
// several selectors are present they must ALL match (AND semantics).
type cancelSelectors struct {
	about  string // lowercase substring the message must contain
	hour   int    // -1 = any
	minute int    // -1 = any; only checked when hour >= 0
	recur  string // recurrence code ("daily", "weekdays", "mon", ...); "" = any
}

var (
	// cancelTriggerRe makes HandleText treat a phrase as a cancellation
	// attempt. A target selector is still required — bulk wipes are gone.
	cancelTriggerRe = regexp.MustCompile(`\b(cancel|delete|remove|stop reminding)\b`)
	// "at 7", "at 7:30 pm"
	cancelAtTimeRe = regexp.MustCompile(`\bat (\d{1,2})(?::(\d{2}))?\s*(am|pm)?\b`)
	// "7 o'clock", "7am", "7:30 pm" (no leading "at")
	cancelClockRe = regexp.MustCompile(`\b(\d{1,2})(?::(\d{2}))?\s*(o'clock|am|pm)\b`)
	// bare "7:23" (e.g. quoting back a timer's announced time)
	cancelHHMMRe = regexp.MustCompile(`\b(\d{1,2}):(\d{2})\b`)
	// recurrence word with optional "every": "weekday alarm", "every monday"
	cancelRecurRe = regexp.MustCompile(`\b(?:every\s+)?(weekday[s]?|day|daily|weekend[s]?|monday|tuesday|wednesday|thursday|friday|saturday|sunday|mon|tues?|weds?|thurs?|thur|fri|sat|sun)\b`)
)

// recurCode maps a spoken day-ish word to the stored recurrence code.
// Shared by recurring-alarm creation (ParseRecurringAlarm) and selective
// cancellation. Returns "" for unrecognized words.
func recurCode(word string) string {
	switch word {
	case "day", "daily":
		return "daily"
	case "weekday", "weekdays":
		return "weekdays"
	case "weekend", "weekends":
		return "weekends"
	}
	for key := range dayWords {
		if strings.HasPrefix(word, key) {
			return key
		}
	}
	return ""
}

// clockFromParts converts regex-captured hour/minute/meridiem groups into a
// 24-hour wall time, mirroring the rules ParseWhen uses ("7 pm" -> 19,
// "12 am" -> 0). ok is false for nonsense like 25:99.
func clockFromParts(hStr, mStr, meridiem string) (hour, minute int, ok bool) {
	hour, err := strconv.Atoi(hStr)
	if err != nil {
		return 0, 0, false
	}
	minute = 0
	if mStr != "" {
		minute, err = strconv.Atoi(mStr)
		if err != nil {
			return 0, 0, false
		}
	}
	switch {
	case meridiem == "pm" && hour < 12:
		hour += 12
	case meridiem == "am" && hour == 12:
		hour = 0
	}
	if hour > 23 || minute > 59 {
		return 0, 0, false
	}
	return hour, minute, true
}

// parseCancelSelectors extracts the cancellation target from speech. It
// returns ok=false when the phrase carries no usable selector ("cancel my
// reminders"), so the caller can ask for clarification instead of cancelling
// blindly or silently doing nothing.
func parseCancelSelectors(text string) (cancelSelectors, bool) {
	t := normalizeNumbers(strings.ToLower(strings.TrimSpace(text)))
	// whisper may render o'clock with a typographic apostrophe
	t = strings.ReplaceAll(t, "\u2019", "'")
	// spoken meridiems that aren't the am/pm words
	t = strings.ReplaceAll(t, "noon", "12 pm")
	t = strings.ReplaceAll(t, "midnight", "12 am")

	sel := cancelSelectors{hour: -1, minute: -1}
	found := false

	if m := cancelAtTimeRe.FindStringSubmatch(t); m != nil {
		if h, mi, ok := clockFromParts(m[1], m[2], m[3]); ok {
			sel.hour, sel.minute = h, mi
			found = true
		}
	} else if m := cancelClockRe.FindStringSubmatch(t); m != nil {
		if h, mi, ok := clockFromParts(m[1], m[2], m[3]); ok {
			sel.hour, sel.minute = h, mi
			found = true
		}
	} else if m := cancelHHMMRe.FindStringSubmatch(t); m != nil {
		if h, mi, ok := clockFromParts(m[1], m[2], ""); ok {
			sel.hour, sel.minute = h, mi
			found = true
		}
	}

	if m := cancelRecurRe.FindStringSubmatch(t); m != nil {
		if code := recurCode(m[1]); code != "" {
			sel.recur = code
			found = true
		}
	}

	if i := strings.Index(t, " about "); i >= 0 {
		about := strings.TrimSpace(t[i+len(" about "):])
		// strip a trailing clock phrase ("about the dentist at 7")
		if m := cancelAtTimeRe.FindString(about); m != "" {
			about = strings.TrimSuffix(about, m)
		} else if m := cancelClockRe.FindString(about); m != "" {
			about = strings.TrimSuffix(about, m)
		} else if m := cancelHHMMRe.FindString(about); m != "" {
			about = strings.TrimSuffix(about, m)
		}
		about = strings.TrimSpace(about)
		about = strings.TrimSuffix(about, " at")
		about = strings.Trim(about, " .,!?")
		// strip leading filler articles ("about the dentist" -> "dentist")
		for _, art := range []string{"the ", "my ", "an ", "a "} {
			about = strings.TrimPrefix(about, art)
		}
		if about != "" {
			sel.about = about
			found = true
		}
	}

	return sel, found
}

// aboutMatches reports whether a stored reminder message satisfies an "about"
// selector. Plain substring match first; then a guarded reverse containment so
// "about the dentist" also finds a reminder stored as "dentist appointment".
func aboutMatches(stored, sel string) bool {
	stored = strings.ToLower(strings.TrimSpace(stored))
	if sel == "" {
		return true // no content selector given
	}
	if stored == "" {
		return false // timers/alarms carry no message
	}
	if strings.Contains(stored, sel) {
		return true
	}
	return len(sel) >= 4 && strings.Contains(sel, stored)
}
