package reminders

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	inMinutesRe = regexp.MustCompile(`\bin (\d+) (?:minutes?|mins?)\b`)
	inHoursRe   = regexp.MustCompile(`\bin (\d+) hours?\b`)
	forDurRe    = regexp.MustCompile(`\bfor (\d+) (seconds?|secs?|minutes?|mins?|hours?)\b`)
	tomorrowRe  = regexp.MustCompile(`\btomorrow\b`)
	atTimeRe    = regexp.MustCompile(`\bat (\d{1,2})(?::(\d{2}))?\s*(am|pm)?\b`)
	remindRe    = regexp.MustCompile(`\bremind me (?:that |to )?`)
)

// whisper typically transcribes small numbers as words ("in two minutes")
// but keeps larger ones as digits ("in 20 minutes"), so normalize both.
var numberWords = map[string]int{
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6,
	"seven": 7, "eight": 8, "nine": 9, "ten": 10, "eleven": 11,
	"twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15,
	"sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19,
	"twenty": 20, "thirty": 30, "forty": 40, "fifty": 50, "sixty": 60,
}

func normalizeNumbers(text string) string {
	words := strings.Fields(text)
	for i, w := range words {
		w = strings.Trim(w, ",.!?')")
		parts := strings.SplitN(w, "-", 2)
		if n, ok := numberWords[parts[0]]; ok {
			if len(parts) == 2 {
				if n2, ok2 := numberWords[parts[1]]; ok2 {
					words[i] = strconv.Itoa(n + n2)
					continue
				}
			}
			words[i] = strconv.Itoa(n)
		}
	}
	return strings.Join(words, " ")
}

// ParseWhen extracts a fire time from speech. Supported: "in N minutes",
// "in an hour", "in N hours", "for N seconds/minutes/hours" (timer durations),
// "at H[:MM] [am|pm]" (next future occurrence), and "tomorrow" (with
// optional time; defaults to 09:00).
func ParseWhen(text string, now time.Time) (time.Time, bool) {
	t := normalizeNumbers(strings.ToLower(strings.TrimSpace(text)))

	if m := forDurRe.FindStringSubmatch(t); m != nil {
		n, _ := strconv.Atoi(m[1])
		switch unit := m[2]; {
		case strings.Contains(unit, "hour"):
			return now.Add(time.Duration(n) * time.Hour), true
		case strings.Contains(unit, "sec"):
			return now.Add(time.Duration(n) * time.Second), true
		default:
			return now.Add(time.Duration(n) * time.Minute), true
		}
	}
	if strings.Contains(t, "for an hour") {
		return now.Add(time.Hour), true
	}
	if m := inMinutesRe.FindStringSubmatch(t); m != nil {
		n, _ := strconv.Atoi(m[1])
		return now.Add(time.Duration(n) * time.Minute), true
	}
	if strings.Contains(t, "in an hour") {
		return now.Add(time.Hour), true
	}
	if m := inHoursRe.FindStringSubmatch(t); m != nil {
		n, _ := strconv.Atoi(m[1])
		return now.Add(time.Duration(n) * time.Hour), true
	}

	hasTomorrow := tomorrowRe.MatchString(t)
	var hour, minute int
	var hasTime bool
	if m := atTimeRe.FindStringSubmatch(t); m != nil {
		hour, _ = strconv.Atoi(m[1])
		minute, _ = strconv.Atoi(m[2])
		if m[3] == "pm" && hour < 12 {
			hour += 12
		} else if m[3] == "am" && hour == 12 {
			hour = 0
		}
		if hour > 23 || minute > 59 {
			return time.Time{}, false
		}
		hasTime = true
	}

	if !hasTomorrow && !hasTime {
		return time.Time{}, false
	}

	base := now
	if hasTomorrow {
		base = now.AddDate(0, 0, 1)
	}
	if !hasTime {
		// "tomorrow" alone defaults to 9 in the morning
		return time.Date(base.Year(), base.Month(), base.Day(), 9, 0, 0, 0, base.Location()), true
	}

	candidate := time.Date(base.Year(), base.Month(), base.Day(), hour, minute, 0, 0, base.Location())
	if !hasTomorrow && !candidate.After(now) {
		// next future occurrence: roll to tomorrow
		candidate = candidate.AddDate(0, 0, 1)
	}
	return candidate, true
}

// ExtractMessage pulls the reminder message out of speech, e.g.
// "remind me to take my meds at 7" -> "take my meds".
func ExtractMessage(text string) string {
	t := normalizeNumbers(strings.ToLower(strings.TrimSpace(text)))
	t = remindRe.ReplaceAllString(t, "")
	t = strings.TrimPrefix(t, "wake me up ")
	// strip time phrases
	t = inMinutesRe.ReplaceAllString(t, " ")
	t = inHoursRe.ReplaceAllString(t, " ")
	t = strings.ReplaceAll(t, "in an hour", " ")
	t = atTimeRe.ReplaceAllString(t, " ")
	t = tomorrowRe.ReplaceAllString(t, " ")
	t = strings.ReplaceAll(t, " to ", " ")
	// collapse whitespace and trim trailing punctuation/connectors
	fields := strings.Fields(t)
	for len(fields) > 0 {
		last := fields[len(fields)-1]
		if last == "to" || last == "at" || last == "in" || last == "," || last == "." {
			fields = fields[:len(fields)-1]
			continue
		}
		break
	}
	return strings.TrimSpace(strings.Join(fields, " "))
}
