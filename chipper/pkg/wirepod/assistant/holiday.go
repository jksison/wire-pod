package assistant

import (
	"fmt"
	"strings"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/holidays"
	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/sysloc"
)

// Holiday questions are answered deterministically from the holidays
// package. The scope defaults to the host's inferred location (sysloc, from
// the OS timezone) unless the question ends with "in <place>". When no
// unambiguous location can be determined (e.g. a generic North American
// Windows timezone that could be US or Canada), holiday questions are NOT
// answered here and fall through to the LLM path — set WIREPOD_LOCATION
// (e.g. "CA:ON" or "PH") to pin the scope.

var regionNames = map[string]string{
	"AB": "Alberta", "BC": "British Columbia", "MB": "Manitoba", "NB": "New Brunswick",
	"NL": "Newfoundland and Labrador", "NS": "Nova Scotia", "NT": "Northwest Territories",
	"NU": "Nunavut", "ON": "Ontario", "PE": "Prince Edward Island", "QC": "Quebec",
	"SK": "Saskatchewan", "YT": "Yukon",
}

// scopeSuffix renders " in Ontario" for region-scoped answers ("" otherwise).
func scopeSuffix(country, region string) string {
	if country == holidays.CountryCanada && region != "" {
		if name, ok := regionNames[region]; ok {
			return " in " + name
		}
	}
	return ""
}

// regionArgs converts a region code to the optional variadic argument the
// holidays package expects (the package ignores regions for US/PH).
func regionArgs(region string) []string {
	if region == "" {
		return nil
	}
	return []string{region}
}

func wordIndex(words []string, target string) int {
	for i, w := range words {
		if w == target {
			return i
		}
	}
	return -1
}

func containsAnyWord(words []string, targets ...string) bool {
	for _, w := range words {
		for _, t := range targets {
			if w == t {
				return true
			}
		}
	}
	return false
}

// titleCase capitalizes the first letter of every word ("family day" ->
// "Family Day") for spoken answers about user-supplied holiday names.
func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		words[i] = capitalize(w)
	}
	return strings.Join(words, " ")
}

// holidayResponse computes the answer to a holiday question against the
// current time. See holidayResponseAt for the testable core.
func holidayResponse(t string) (string, bool) {
	return holidayResponseAt(t, time.Now())
}

// holidayResponseAt computes the answer to a holiday question against an
// explicit "now" (optionally shifted into an "in <place>" timezone).
// Returns ("", false) when the phrase is not a holiday question or the
// location scope is undetermined.
func holidayResponseAt(t string, now time.Time) (string, bool) {
	phrase, place, hasPlace := splitPlace(t)
	info := sysloc.Detect()
	country, region := info.Country, info.Region
	if hasPlace {
		country, region = place.Country, place.Region
	}
	if country == "" {
		return "", false // unknown/ambiguous location — fall through to the LLM
	}
	if place.Zone != "" {
		if loc, err := time.LoadLocation(place.Zone); err == nil {
			now = now.In(loc)
		}
	}

	t = normalizePhrase(phrase)
	words := strings.Fields(t)
	if len(words) == 0 {
		return "", false
	}
	suffix := scopeSuffix(country, region)

	// 1) forms containing "holiday": today/tomorrow, a specific date, or a
	//    bare "is it a holiday" (defaults to today).
	if containsWord(words, "holiday") {
		day, label := now, "today"
		explicit := false
		switch {
		case containsWord(words, "tomorrow"):
			day, label, explicit = now.AddDate(0, 0, 1), "tomorrow", true
		case containsWord(words, "today"):
			explicit = true
		default:
			if idx := wordIndex(words, "holiday"); idx > 0 {
				if d, ok := parseSpecificDate(words[:idx], now); ok {
					h, isHol := holidays.HolidayOn(country, d, regionArgs(region)...)
					if isHol {
						return fmt.Sprintf("Yes, %s is %s%s.", plainDate(d), h.Name, suffix), true
					}
					return fmt.Sprintf("No, %s is not a holiday%s.", plainDate(d), suffix), true
				}
			}
			if isQuestionStart(words) && !containsAnyWord(words,
				"what", "what's", "whats", "when", "which", "how") {
				explicit = true // bare "is it a holiday" means today
			}
		}
		if explicit {
			if h, ok := holidays.HolidayOn(country, day, regionArgs(region)...); ok {
				return fmt.Sprintf("Yes, %s is %s%s.", label, h.Name, suffix), true
			}
			return fmt.Sprintf("No, %s is not a holiday%s.", label, suffix), true
		}
	}

	// 2) next-holiday forms
	switch t {
	case "what is the next holiday", "whats the next holiday", "what's the next holiday",
		"next holiday", "when is the next holiday", "what holiday is next":
		h, err := holidays.NextHoliday(country, now, regionArgs(region)...)
		if err != nil {
			return "", false
		}
		return fmt.Sprintf("The next holiday is %s on %s%s.", h.Name, dateLabel(h.Observance), suffix), true
	}

	// 3) named-holiday forms: "when is thanksgiving", "how many days until
	//    christmas", "what is the date of family day"
	query := ""
	untilMode := false
	for _, p := range []string{"how many days until ", "days until ", "how far until "} {
		if strings.HasPrefix(t, p) {
			query = strings.TrimSuffix(strings.TrimPrefix(t, p), "?")
			untilMode = true
			break
		}
	}
	if query == "" {
		for _, p := range []string{"when is ", "whens ", "when will be ",
			"what is the date of ", "what's the date of "} {
			if strings.HasPrefix(t, p) {
				query = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(t, p), " this year"))
				break
			}
		}
	}
	if query != "" {
		h, err := holidays.HolidayByName(country, query, now, regionArgs(region)...)
		if err != nil {
			if region != "" && !untilMode {
				// region is known and the holiday simply isn't observed there
				return fmt.Sprintf("%s is not a holiday%s.", titleCase(query), suffix), true
			}
			return "", false // unknown name — let the LLM try
		}
		if untilMode {
			switch n := holidays.DaysUntil(now, h.Observance); n {
			case 0:
				return fmt.Sprintf("%s is today%s.", h.Name, suffix), true
			case 1:
				return fmt.Sprintf("%s is tomorrow%s.", h.Name, suffix), true
			default:
				return fmt.Sprintf("%s is in %d days%s.", h.Name, n, suffix), true
			}
		}
		return fmt.Sprintf("%s is on %s%s.", h.Name, dateLabel(h.Observance), suffix), true
	}

	return "", false
}

func handleHoliday(t, esn string) bool {
	resp, ok := holidayResponse(t)
	if !ok {
		return false
	}
	logger.Println("Assistant: answering holiday question for " + esn)
	speak(esn, resp)
	return true
}
