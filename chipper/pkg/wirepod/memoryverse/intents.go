package memoryverse

import (
	"strconv"
	"strings"
	"time"
)

// Voice-command parsing for the Memory Verse feature. Every phrase must
// contain "memory verse" (or "memory verses") to be recognized, so the
// parser cannot collide with wire-pod's existing intents, the LLM-facts
// "remember that ..." commands, or ordinary conversation.

type reqKind int

const (
	kindNew       reqKind = iota // "memory verse", "a love memory verse"
	kindRecall                   // "what memory verses did you read yesterday?"
	kindReadAloud                // "read the memory verses from yesterday"
	kindFollowUp                 // "read them" / "read the full text"
)

// supportedTags are the only categories recognized in speech. Each maps to
// the primary tag seeded onto starter references.
var supportedTags = []string{
	"praise", "love", "hope", "faith", "salvation",
	"prayer", "peace", "courage", "wisdom", "service",
}

var tagSet = func() map[string]bool {
	m := map[string]bool{}
	for _, t := range supportedTags {
		m[t] = true
	}
	return m
}()

// categoryList is the spoken list of supported categories.
const categoryList = "praise, love, hope, faith, salvation, prayer, peace, courage, wisdom, and service"

// followUpPhrases trigger a full-text reading of the most recent recall.
var followUpPhrases = map[string]bool{
	"read them":            true,
	"read them all":        true,
	"read those verses":    true,
	"read the verses":      true,
	"read the full text":   true,
	"read full text":       true,
	"read it":              true,
	"read that verse":      true,
	"read them again":      true,
	"read the verse again": true,
}

type parsedRequest struct {
	Kind reqKind
	Tag  string // supported category (kindNew only)
	// UnknownTag is set when the speaker asked "about X" / "for X" and X is
	// not a supported category; HandleText replies helpfully instead.
	UnknownTag string
	Day        string // resolved local day key (recall / read-aloud)
	Label      string // spoken label: "today", "yesterday", "December 20"
	Problem    string // non-empty when the date cannot be used; a full spoken reply
}

// normalizePhrase lowercases, trims punctuation, drops commas, and collapses
// whitespace so "Memory Verse, on December 20th!" parses like a template.
func normalizePhrase(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	t = strings.TrimRight(t, ".!?")
	t = strings.ReplaceAll(t, ",", " ")
	t = strings.Join(strings.Fields(t), " ")
	return t
}

var monthNums = map[string]time.Month{
	"january": 1, "jan": 1, "february": 2, "feb": 2, "march": 3, "mar": 3,
	"april": 4, "apr": 4, "may": 5, "june": 6, "jun": 6, "july": 7, "jul": 7,
	"august": 8, "aug": 8, "september": 9, "sep": 9, "sept": 9,
	"october": 10, "oct": 10, "november": 11, "nov": 11, "december": 12, "dec": 12,
}

var monthNames = [12]string{
	"January", "February", "March", "April", "May", "June",
	"July", "August", "September", "October", "November", "December",
}

// stripOrdinal removes english ordinal suffixes: "20th" -> "20".
func stripOrdinal(tok string) string {
	for _, suf := range []string{"st", "nd", "rd", "th"} {
		if len(tok) > len(suf) && strings.HasSuffix(tok, suf) {
			return tok[:len(tok)-len(suf)]
		}
	}
	return tok
}

// parseMemoryVersePhrase decides whether t is a Memory Verse command and,
// if so, what kind. now is the current instant; all date resolution happens
// in the configured timezone.
func parseMemoryVersePhrase(t string, nowT time.Time) (parsedRequest, bool) {
	t = normalizePhrase(t)
	if t == "" {
		return parsedRequest{}, false
	}

	// Exact follow-ups ("read them") only make sense right after a recall;
	// HandleText checks lastRecall and lets other handlers try if absent.
	// These phrases carry no "memory verse" token, so they are matched
	// before the containment gate below.
	if followUpPhrases[t] {
		return parsedRequest{Kind: kindFollowUp}, true
	}

	if !strings.Contains(t, "memory verse") {
		return parsedRequest{}, false
	}
	words := strings.Fields(t)

	todayKey := dayKey(nowT)

	// Resolve any spoken date once; it drives all three modes below.
	date := extractSpokenDate(words, nowT)

	// "read the memory verses from yesterday" / "read ... on december 20"
	if strings.HasPrefix(t, "read") && date.found && date.usable {
		return parsedRequest{Kind: kindReadAloud, Day: date.day, Label: date.label}, true
	}
	// "what memory verses did you read today?"
	if strings.Contains(t, "you read") {
		req := parsedRequest{Kind: kindRecall, Day: todayKey, Label: "today"}
		if date.found {
			if !date.usable {
				req.Problem = date.problem
			} else {
				req.Day, req.Label = date.day, date.label
			}
		}
		return req, true
	}
	if date.found && strings.HasPrefix(t, "read") {
		// date present but unusable, still a read request: surface the problem
		return parsedRequest{Kind: kindReadAloud, Problem: date.problem}, true
	}

	// Otherwise: a request for a new verse, optionally categorized.
	tag, unknown := extractTag(words)
	return parsedRequest{Kind: kindNew, Tag: tag, UnknownTag: unknown}, true
}

type spokenDate struct {
	found   bool   // a month name (or today/yesterday) was mentioned
	usable  bool   // resolved to a concrete retained day
	day     string // day key
	label   string // spoken label
	problem string // full spoken reply when not usable
}

// extractSpokenDate finds "today", "yesterday", or "<month> <day>[ <year>]"
// (ordinals like "20th" and both word orders around "of" are accepted) and
// resolves it to a local day. A month/day without a year means the most
// recent occurrence that is not in the future; dates outside the retained
// window or still in the future are reported as problems.
func extractSpokenDate(words []string, nowT time.Time) spokenDate {
	joined := strings.Join(words, " ")
	switch {
	case strings.Contains(joined, "day after tomorrow"):
		return spokenDate{found: true, problem: "I can only recall memory verses from the last 60 days."}
	case containsWord(words, "today"):
		k := dayKey(nowT)
		return spokenDate{found: true, usable: true, day: k, label: "today"}
	case containsWord(words, "yesterday"):
		k := dayKey(nowT.AddDate(0, 0, -1))
		return spokenDate{found: true, usable: true, day: k, label: "yesterday"}
	}

	// month name + adjacent day number
	month, day, dayPos := time.Month(0), 0, -1
	monthSeen := time.Month(0)
	for i, w := range words {
		m, ok := monthNums[w]
		if !ok {
			continue
		}
		monthSeen = m
		candidates := []int{}
		if i+1 < len(words) {
			candidates = append(candidates, i+1)
		}
		if i-1 >= 0 {
			candidates = append(candidates, i-1)
		}
		if i-2 >= 0 && words[i-1] == "of" {
			candidates = append(candidates, i-2)
		}
		for _, c := range candidates {
			if n, ok := parseDayToken(words[c]); ok {
				month, day, dayPos = m, n, c
				break
			}
		}
		if dayPos >= 0 {
			break
		}
	}
	if monthSeen == 0 {
		return spokenDate{}
	}
	month = monthSeen
	if day == 0 {
		// A stray year ("december 2025") means the speaker tried to give a
		// date we could not parse; a bare month ("in may") is not a date
		// attempt and must not hijack the phrase.
		for _, w := range words {
			if y, err := strconv.Atoi(w); err == nil && y >= 1900 && y <= 2200 {
				return spokenDate{found: true, problem: "I couldn't understand that date. Try a full date like December 20."}
			}
		}
		return spokenDate{}
	}

	// optional explicit year right after the day ("december 20 2024")
	year, hasYear := 0, false
	if dayPos+1 < len(words) {
		if y, err := strconv.Atoi(words[dayPos+1]); err == nil && y >= 1900 && y <= 2200 {
			year, hasYear = y, true
		}
	}

	tz := zone()
	nowLocal := nowT.In(tz)
	today := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 12, 0, 0, 0, tz)
	curYear, prevYear := nowLocal.Year(), nowLocal.Year()-1
	validCur := day >= 1 && day <= daysInMonth(curYear, month)
	validPrev := day >= 1 && day <= daysInMonth(prevYear, month)
	if !validCur && !validPrev {
		return spokenDate{found: true, problem: "There is no " + monthNames[month-1] + " " + strconv.Itoa(day) + ". Try a real date like December 20."}
	}

	var target time.Time
	if hasYear {
		target = time.Date(year, month, day, 12, 0, 0, 0, tz)
	} else if validCur {
		target = time.Date(curYear, month, day, 12, 0, 0, 0, tz)
		if target.After(today) {
			// most recent occurrence that is not in the future
			if validPrev {
				target = time.Date(prevYear, month, day, 12, 0, 0, 0, tz)
			} else {
				// e.g. "february 29" asked in a non-leap year whose previous
				// year was also not leap: nothing valid in the recent past
				return spokenDate{found: true, problem: "There is no " + monthNames[month-1] + " " + strconv.Itoa(day) + " in the last two years. Try a real date like December 20."}
			}
		}
	} else {
		// this year's date is impossible (e.g. Feb 29): use last year's
		target = time.Date(prevYear, month, day, 12, 0, 0, 0, tz)
	}
	if target.After(today) {
		return spokenDate{found: true, problem: dateLabelWithYear(target) + " hasn't happened yet. I can recall memory verses from the last 60 days."}
	}
	k := target.Format(dayLayout)
	if k < cutoffDay(nowT) {
		return spokenDate{found: true, problem: "I only keep 60 days of memory verse history, and " + dateLabelWithYear(target) + " is older than that."}
	}
	label := target.Format("January 2")
	if target.Year() != nowLocal.Year() || hasYear {
		label = dateLabelWithYear(target)
	}
	return spokenDate{found: true, usable: true, day: k, label: label}
}

func parseDayToken(tok string) (int, bool) {
	n, err := strconv.Atoi(stripOrdinal(strings.Trim(tok, ".")))
	if err != nil || n < 1 || n > 31 {
		return 0, false
	}
	return n, true
}

func daysInMonth(year int, m time.Month) int {
	// day 0 of the next month is the last day of this one
	return time.Date(year, m+1, 0, 12, 0, 0, 0, time.UTC).Day()
}

func dateLabelWithYear(t time.Time) string {
	return t.Format("January 2") + ", " + strconv.Itoa(t.Year())
}

func containsWord(words []string, target string) bool {
	for _, w := range words {
		if w == target {
			return true
		}
	}
	return false
}

// tagWords are grammar words that never count as an unknown category even
// when they follow "about"/"for".
var tagStopWords = map[string]bool{
	"you": true, "your": true, "yours": true, "it": true, "its": true,
	"this": true, "that": true, "these": true, "those": true,
	"me": true, "my": true, "we": true, "us": true, "i": true,
	"is": true, "are": true, "was": true, "were": true, "be": true,
	"do": true, "does": true, "did": true, "can": true, "could": true,
	"would": true, "should": true, "said": true, "says": true,
	"read": true, "reading": true, "and": true, "or": true,
	"here": true, "there": true, "now": true, "again": true,
}

// extractTag finds the requested category. Recognized forms:
//   - "memory verse about hope" / "a verse for courage"
//   - "give me a love memory verse" (tag word directly before "memory")
//
// A tag after "about"/"for" that is not supported is reported as unknown so
// the robot can reply helpfully instead of silently ignoring it.
func extractTag(words []string) (tag string, unknown string) {
	for i, w := range words {
		if w != "about" && w != "for" {
			continue
		}
		// first non-article word after "about"/"for"
		tok := ""
		for j := i + 1; j < len(words); j++ {
			c := strings.ToLower(words[j])
			if c == "a" || c == "an" || c == "the" || c == "some" {
				continue
			}
			tok = c
			break
		}
		if tok == "" || tagStopWords[tok] {
			break
		}
		if tagSet[tok] {
			return tok, ""
		}
		// tolerate plurals: "verses about prayers"
		if len(tok) > 3 && strings.HasSuffix(tok, "s") && tagSet[strings.TrimSuffix(tok, "s")] {
			return strings.TrimSuffix(tok, "s"), ""
		}
		if len(tok) > 2 && isAlpha(tok) {
			return "", tok
		}
		break
	}
	// "<tag> memory verse" form
	for i, w := range words {
		if w == "memory" && i > 0 {
			prev := strings.ToLower(words[i-1])
			if tagSet[prev] {
				return prev, ""
			}
		}
	}
	return "", ""
}

func isAlpha(s string) bool {
	for _, r := range s {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return len(s) > 0
}
