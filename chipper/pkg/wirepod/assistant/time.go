package assistant

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/sysloc"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

// Time and date questions are answered deterministically from the server's
// clock instead of being routed to the LLM: the model has no idea what time
// it is, so asking it only produces hallucinated answers. Responses are
// localized to the configured STT language (same codes as intent-data/*.json).

type timeLocale struct {
	// patterns are lowercase question phrases with no surrounding punctuation.
	patterns map[string]bool
	// format builds the spoken answer for a given moment.
	format func(t time.Time) string
}

func clock24(t time.Time) string {
	return fmt.Sprintf("%02d:%02d", t.Hour(), t.Minute())
}

func clock12(t time.Time) string {
	h := t.Hour() % 12
	if h == 0 {
		h = 12
	}
	ampm := "AM"
	if t.Hour() >= 12 {
		ampm = "PM"
	}
	return fmt.Sprintf("%d:%02d %s", h, t.Minute(), ampm)
}

var (
	enWeekdays = [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	enMonths   = [12]string{"January", "February", "March", "April", "May", "June",
		"July", "August", "September", "October", "November", "December"}
)

var timeLocales = map[string]timeLocale{
	"en": {
		patterns: map[string]bool{
			"what time is it":          true,
			"what is the time":         true,
			"whats the time":           true,
			"what's the time":          true,
			"tell me the time":         true,
			"do you know the time":     true,
			"current time":             true,
			"what is the current time": true,
			"whats the current time":   true,
			"what day is it":           true,
			"what day is it today":     true,
			"what day is today":        true,
			"whats the day":            true,
			"what's the day":           true,
			"whats the date":           true,
			"what's the date":          true,
			"what is the date":         true,
			"what is the date today":   true,
			"whats todays date":        true,
			"what's todays date":       true,
			"what is todays date":      true,
			"todays date":              true,
			"today's date":             true,
		},
		format: func(t time.Time) string {
			return fmt.Sprintf("It's %s on %s, %s %d, %d.",
				clock12(t), enWeekdays[t.Weekday()], enMonths[t.Month()-1], t.Day(), t.Year())
		},
	},
	"de": {
		patterns: map[string]bool{
			"wie spat ist es":         true,
			"wie spat haben wir":      true,
			"which time is it":        true,
			"sag mir die zeit":        true,
			"welcher tag ist heute":   true,
			"welches datum haben wir": true,
			"welches datum ist heute": true,
		},
		format: func(t time.Time) string {
			deDays := [7]string{"Sonntag", "Montag", "Dienstag", "Mittwoch", "Donnerstag", "Freitag", "Samstag"}
			deMonths := [12]string{"Januar", "Februar", "März", "April", "Mai", "Juni",
				"Juli", "August", "September", "Oktober", "November", "Dezember"}
			return fmt.Sprintf("Es ist %s Uhr. Heute ist %s, der %d. %s %d.",
				clock24(t), deDays[t.Weekday()], t.Day(), deMonths[t.Month()-1], t.Year())
		},
	},
	"es": {
		patterns: map[string]bool{
			"que hora es":      true,
			"tienes la hora":   true,
			"dime la hora":     true,
			"hora actual":      true,
			"que dia es":       true,
			"que dia es hoy":   true,
			"cual es la fecha": true,
			"cuál es la fecha": true,
			"fecha de hoy":     true,
			"que fecha es hoy": true,
		},
		format: func(t time.Time) string {
			esDays := [7]string{"domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"}
			esMonths := [12]string{"enero", "febrero", "marzo", "abril", "mayo", "junio",
				"julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"}
			return fmt.Sprintf("Son las %s. Hoy es %s, %d de %s de %d.",
				clock24(t), esDays[t.Weekday()], t.Day(), esMonths[t.Month()-1], t.Year())
		},
	},
	"fr": {
		patterns: map[string]bool{
			"quelle heure est il":   true,
			"quelle heure est-ce":   true,
			"donne l heure":         true,
			"on est quelle heure":   true,
			"quel jour sommes nous": true,
			"quel jour est on":      true,
			"quelle est la date":    true,
			"date du jour":          true,
		},
		format: func(t time.Time) string {
			frDays := [7]string{"dimanche", "lundi", "mardi", "mercredi", "jeudi", "vendredi", "samedi"}
			frMonths := [12]string{"janvier", "février", "mars", "avril", "mai", "juin",
				"juillet", "août", "septembre", "octobre", "novembre", "décembre"}
			return fmt.Sprintf("Il est %02d h %02d. Nous sommes %s %d %s %d.",
				t.Hour(), t.Minute(), frDays[t.Weekday()], t.Day(), frMonths[t.Month()-1], t.Year())
		},
	},
	"it": {
		patterns: map[string]bool{
			"che ora e":         true,
			"che ora è":         true,
			"dmi l ora":         true,
			"dimmi l'ora":       true,
			"che giorno e":      true,
			"che giorno è":      true,
			"che giorno e oggi": true,
			"gia quanto":        true,
			"gia quanto è":      true,
		},
		format: func(t time.Time) string {
			itDays := [7]string{"domenica", "lunedì", "martedì", "mercoledì", "giovedì", "venerdì", "sabato"}
			itMonths := [12]string{"gennaio", "febbraio", "marzo", "aprile", "maggio", "giugno",
				"luglio", "agosto", "settembre", "ottobre", "novembre", "dicembre"}
			return fmt.Sprintf("Sono le %s. Oggi è %s, %d %s %d.",
				clock24(t), itDays[t.Weekday()], t.Day(), itMonths[t.Month()-1], t.Year())
		},
	},
	"nl": {
		patterns: map[string]bool{
			"hoe laat is het":         true,
			"heeft u de tijd":         true,
			"zeg de tijd":             true,
			"wat is de datum":         true,
			"wat is de datum vandaag": true,
			"welke dag is het":        true,
			"welke dag vandaag":       true,
		},
		format: func(t time.Time) string {
			nlDays := [7]string{"zondag", "maandag", "dinsdag", "woensdag", "donderdag", "vrijdag", "zaterdag"}
			nlMonths := [12]string{"januari", "februari", "maart", "april", "mei", "juni",
				"juli", "augustus", "september", "oktober", "november", "december"}
			return fmt.Sprintf("Het is %s. Vandaag is het %s %d %s %d.",
				clock24(t), nlDays[t.Weekday()], t.Day(), nlMonths[t.Month()-1], t.Year())
		},
	},
	"pl": {
		patterns: map[string]bool{
			"ktora jest godzina":      true,
			"która jest godzina":      true,
			"podaj godzine":           true,
			"podaj godzinę":           true,
			"jaki jest dzien":         true,
			"jaki jest dzień":         true,
			"jaki jest dzisiaj dzien": true,
			"ktora data":              true,
			"która data":              true,
			"dziś data":               true,
		},
		format: func(t time.Time) string {
			plDays := [7]string{"niedziela", "poniedziałek", "wtorek", "środa", "czwartek", "piątek", "sobota"}
			plMonths := [12]string{"stycznia", "lutego", "marca", "kwietnia", "maja", "czerwca",
				"lipca", "sierpnia", "września", "października", "listopada", "grudnia"}
			return fmt.Sprintf("Jest %s. Dziś jest %s, %d %s %d roku.",
				clock24(t), plDays[t.Weekday()], t.Day(), plMonths[t.Month()-1], t.Year())
		},
	},
	"pt": {
		patterns: map[string]bool{
			"que horas sao":  true,
			"que horas são":  true,
			"que horas tem":  true,
			"diz as horas":   true,
			"que dia e hoje": true,
			"que dia é hoje": true,
			"qual e a data":  true,
			"qual é a data":  true,
			"data de hoje":   true,
		},
		format: func(t time.Time) string {
			ptDays := [7]string{"domingo", "segunda-feira", "terça-feira", "quarta-feira",
				"quinta-feira", "sexta-feira", "sábado"}
			ptMonths := [12]string{"janeiro", "fevereiro", "março", "abril", "maio", "junho",
				"julho", "agosto", "setembro", "outubro", "novembro", "dezembro"}
			return fmt.Sprintf("São %d horas e %02d minutos. Hoje é %s, %d de %s de %d.",
				t.Hour(), t.Minute(), ptDays[t.Weekday()], t.Day(), ptMonths[t.Month()-1], t.Year())
		},
	},
	"ru": {
		patterns: map[string]bool{
			"ktory chas":            true,
			"который час":           true,
			"skolko vremeni":        true,
			"сколько времени":       true,
			"kakoy segodnya den":    true,
			"какой сегодня день":    true,
			"kakoe segodnya chislo": true,
			"какое сегодня число":   true,
		},
		format: func(t time.Time) string {
			ruDays := [7]string{"воскресенье", "понедельник", "вторник", "среда", "четверг", "пятница", "суббота"}
			ruMonths := [12]string{"января", "февраля", "марта", "апреля", "мая", "июня",
				"июля", "августа", "сентября", "октября", "ноября", "декабря"}
			return fmt.Sprintf("Сейчас %s. Сегодня %s, %d %s %d года.",
				clock24(t), ruDays[t.Weekday()], t.Day(), ruMonths[t.Month()-1], t.Year())
		},
	},
	"tr": {
		patterns: map[string]bool{
			"saat kac":             true,
			"bugün günlerden ne":   true,
			"hangi gün bugün":      true,
			"bugünün tarihi nedir": true,
			"hangi tarihiniz":      true,
		},
		format: func(t time.Time) string {
			trDays := [7]string{"Pazar", "Pazartesi", "Salı", "Çarşamba", "Perşembe", "Cuma", "Cumartesi"}
			trMonths := [12]string{"Ocak", "Şubat", "Mart", "Nisan", "Mayıs", "Haziran",
				"Temmuz", "Ağustos", "Eylül", "Ekim", "Kasım", "Aralık"}
			return fmt.Sprintf("Saat %s. Bugün %s, %d %s %d.",
				clock24(t), trDays[t.Weekday()], t.Day(), trMonths[t.Month()-1], t.Year())
		},
	},
	"uk": {
		patterns: map[string]bool{
			"kotora godina":       true,
			"котра година":        true,
			"yakoy sehodni den":   true,
			"який сьогодні день":  true,
			"yake sehodni chyslo": true,
			"яке сьогодні число":  true,
		},
		format: func(t time.Time) string {
			ukDays := [7]string{"неділя", "понеділок", "вівторок", "середа", "четвер", "п'ятниця", "субота"}
			ukMonths := [12]string{"січня", "лютого", "березня", "квітня", "травня", "червня",
				"липня", "серпня", "вересня", "жовтня", "листопада", "грудня"}
			return fmt.Sprintf("Зараз %s. Сьогодні %s, %d %s %d року.",
				clock24(t), ukDays[t.Weekday()], t.Day(), ukMonths[t.Month()-1], t.Year())
		},
	},
	"vi": {
		patterns: map[string]bool{
			"may gio roi":        true,
			"mấy giờ rồi":        true,
			"hom nay la thu may": true,
			"hôm nay là thứ mấy": true,
			"bao nhieu gio":      true,
			"nay bao nhieu ngay": true,
		},
		format: func(t time.Time) string {
			viDays := [7]string{"Chủ Nhật", "Thứ Hai", "Thứ Ba", "Thứ Tư", "Thứ Năm", "Thứ Sáu", "Thứ Bảy"}
			return fmt.Sprintf("Bây giờ là %d giờ %02d phút. Hôm nay là %s, ngày %d tháng %d năm %d.",
				t.Hour(), t.Minute(), viDays[t.Weekday()], t.Day(), int(t.Month()), t.Year())
		},
	},
	"zh": {
		patterns: map[string]bool{
			"xianzai ji dian":     true,
			"现在几点":                true,
			"几点了":                 true,
			"jin tian xing qi ji": true,
			"今天星期几":               true,
			"今天是几号":               true,
			"今天的日期":               true,
		},
		format: func(t time.Time) string {
			zhDays := [7]string{"星期日", "星期一", "星期二", "星期三", "星期四", "星期五", "星期六"}
			return fmt.Sprintf("现在是%d点%d分。今天是%d年%d月%d日，%s。",
				t.Hour(), t.Minute(), t.Year(), int(t.Month()), t.Day(), zhDays[t.Weekday()])
		},
	},
	"ko": {
		patterns: map[string]bool{
			"joge eottyeo yo": true,
			"지금 몇 시예요":        true,
			"imeot makkaeyo":  true,
			"오늘 며칠이에요":        true,
			"oenal jjokae":    true,
		},
		format: func(t time.Time) string {
			koDays := [7]string{"일요일", "월요일", "화요일", "수요일", "목요일", "금요일", "토요일"}
			h := t.Hour()
			ampm := "오전"
			if h >= 12 {
				ampm = "오후"
				if h > 12 {
					h -= 12
				}
			}
			if h == 0 {
				h = 12
			}
			return fmt.Sprintf("현재 시각은 %s %d시 %02d분입니다. 오늘은 %d년 %d월 %d일 %s입니다.",
				ampm, h, t.Minute(), t.Year(), int(t.Month()), t.Day(), koDays[t.Weekday()])
		},
	},
}

// ---- deterministic date arithmetic ----
//
// Handles common English date-math questions ("what's the date next monday?",
// "is december 25 a friday?", "what date is it in 3 days?") without involving
// the LLM. Phrasings that don't match fall through, where the LLM answers
// using the date anchor injected in ttr.CreateAIReq. Answers are in English;
// non-English phrasings won't match these patterns and take the LLM path.

var parseWeekdays = map[string]time.Weekday{
	"sunday": time.Sunday, "monday": time.Monday, "tuesday": time.Tuesday,
	"wednesday": time.Wednesday, "thursday": time.Thursday, "friday": time.Friday,
	"saturday": time.Saturday,
}

var parseMonths = map[string]time.Month{
	"january": 1, "jan": 1, "february": 2, "feb": 2, "march": 3, "april": 4, "apr": 4,
	"may": 5, "june": 6, "jun": 6, "july": 7, "jul": 7, "august": 8, "aug": 8,
	"september": 9, "sep": 9, "sept": 9, "october": 10, "oct": 10, "november": 11, "nov": 11,
	"december": 12, "dec": 12,
}

var wordNumbers = map[string]int{
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5, "six": 6, "seven": 7,
	"eight": 8, "nine": 9, "ten": 10,
}

func normalizePhrase(t string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(t))), " ")
}

// plainDate renders a date without the weekday: "December 25, 2026".
func plainDate(t time.Time) string {
	return fmt.Sprintf("%s %d, %d", enMonths[t.Month()-1], t.Day(), t.Year())
}

// dateLabel renders a date with the weekday: "Friday, December 25, 2026".
func dateLabel(t time.Time) string {
	return fmt.Sprintf("%s, %s %d, %d", enWeekdays[t.Weekday()], enMonths[t.Month()-1], t.Day(), t.Year())
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// parseCount accepts decimal digits or small number words.
func parseCount(tok string) (int, bool) {
	if n, err := strconv.Atoi(tok); err == nil && n > 0 && n <= 366 {
		return n, true
	}
	if n, ok := wordNumbers[tok]; ok {
		return n, true
	}
	return 0, false
}

// stripOrdinal removes english ordinal suffixes: "25th" -> "25".
func stripOrdinal(tok string) string {
	for _, suf := range []string{"st", "nd", "rd", "th"} {
		if len(tok) > len(suf) && strings.HasSuffix(tok, suf) {
			return tok[:len(tok)-len(suf)]
		}
	}
	return tok
}

func isQuestionStart(words []string) bool {
	if len(words) == 0 {
		return false
	}
	switch words[0] {
	case "what", "what's", "whats", "when", "when's", "whens", "which",
		"is", "does", "will", "was", "did", "tell":
		return true
	}
	return false
}

func containsWord(words []string, target string) bool {
	for _, w := range words {
		if w == target {
			return true
		}
	}
	return false
}

// nextOccurrenceOf returns the next time a month/day falls on or after today
// (this year if still upcoming, otherwise next year). Invalid dates
// (e.g. February 30) are rejected.
func nextOccurrenceOf(month time.Month, day int, now time.Time) (time.Time, bool) {
	if day < 1 || day > 31 {
		return time.Time{}, false
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for _, y := range []int{now.Year(), now.Year() + 1} {
		cand := time.Date(y, month, day, 0, 0, 0, 0, now.Location())
		if cand.Month() == month && cand.Day() == day && !cand.Before(today) {
			return cand, true
		}
	}
	return time.Time{}, false
}

// offsetWeekday returns the next/last/this occurrence of a weekday.
// "next monday" said on a Monday means the following week (+7).
func offsetWeekday(now time.Time, wd time.Weekday, which string) time.Time {
	switch which {
	case "next":
		delta := (int(wd) - int(now.Weekday()) + 7) % 7
		if delta == 0 {
			delta = 7
		}
		return now.AddDate(0, 0, delta)
	case "last":
		back := (int(now.Weekday()) - int(wd) + 7) % 7
		if back == 0 {
			back = 7
		}
		return now.AddDate(0, 0, -back)
	default: // "this"
		return now.AddDate(0, 0, (int(wd)-int(now.Weekday())+7)%7)
	}
}

// specificDateResponse answers questions about a calendar date such as
// "is december 25 a friday" or "what day is december 25". Requires a month
// name and an adjacent day number, so it never fires on unrelated phrases.
func specificDateResponse(words []string, now time.Time) (string, bool) {
	target, ok := parseSpecificDate(words, now)
	if !ok {
		return "", false
	}

	// yes/no form: "is/does/will/was <date> (a|on|fall on) <weekday>"
	if len(words) > 0 {
		switch words[0] {
		case "is", "does", "will", "was", "did":
			for _, w := range words {
				if wd, ok := parseWeekdays[w]; ok {
					if target.Weekday() == wd {
						return fmt.Sprintf("Yes, %s is a %s.", plainDate(target), enWeekdays[wd]), true
					}
					return fmt.Sprintf("No, %s is a %s.", plainDate(target), enWeekdays[target.Weekday()]), true
				}
			}
		}
	}
	// what/when form: "what day is december 25"
	if words[0] == "what" || words[0] == "what's" || words[0] == "whats" ||
		words[0] == "when" || words[0] == "which" {
		return fmt.Sprintf("%s is a %s.", plainDate(target), enWeekdays[target.Weekday()]), true
	}
	return "", false
}

// parseSpecificDate finds a calendar date (month name + adjacent day number,
// in any of "december 25", "25 december", "25th of december") within words
// and returns its next occurrence on or after now. Invalid dates are
// rejected. Shared by the weekday-question parser and the holiday handler.
func parseSpecificDate(words []string, now time.Time) (time.Time, bool) {
	month, day, found := time.January, 0, false
	for i, w := range words {
		m, ok := parseMonths[w]
		if !ok {
			continue
		}
		// the day may follow the month ("december 25"), precede it
		// ("25 december"), or precede it via "of" ("25th of december")
		candidates := []string{}
		if i+1 < len(words) {
			candidates = append(candidates, words[i+1])
		}
		if i-1 >= 0 {
			candidates = append(candidates, words[i-1])
		}
		if i-2 >= 0 && words[i-1] == "of" {
			candidates = append(candidates, words[i-2])
		}
		for _, c := range candidates {
			if n, ok := parseCount(stripOrdinal(c)); ok && n >= 1 && n <= 31 {
				month, day, found = m, n, true
				break
			}
		}
		if found {
			break
		}
	}
	if !found {
		return time.Time{}, false
	}
	return nextOccurrenceOf(month, day, now)
}

// weekdayOffsetResponse answers "what's the date next monday" style questions.
func weekdayOffsetResponse(words []string, now time.Time) (string, bool) {
	if len(words) < 2 {
		return "", false
	}
	wd, ok := parseWeekdays[words[len(words)-1]]
	if !ok {
		return "", false
	}
	for _, w := range words {
		if w != "next" && w != "last" && w != "this" {
			continue
		}
		if !isQuestionStart(words) && !containsWord(words, "date") && !containsWord(words, "day") {
			return "", false
		}
		target := offsetWeekday(now, wd, w)
		verb := "is"
		if w == "last" {
			verb = "was"
		}
		return fmt.Sprintf("%s %s %s %s.", capitalize(w), enWeekdays[wd], verb, plainDate(target)), true
	}
	return "", false
}

// relativeDayResponse answers "what's the date tomorrow" style questions.
func relativeDayResponse(words []string, now time.Time) (string, bool) {
	joined := strings.Join(words, " ")
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())

	var target time.Time
	var label string
	switch {
	case strings.Contains(joined, "day after tomorrow"):
		target, label = today.AddDate(0, 0, 2), "The day after tomorrow"
	case containsWord(words, "tomorrow"):
		target, label = today.AddDate(0, 0, 1), "Tomorrow"
	case containsWord(words, "yesterday"):
		target, label = today.AddDate(0, 0, -1), "Yesterday"
	default:
		return "", false
	}
	// require a question about the date/day, not a bare statement
	if !isQuestionStart(words) && !containsWord(words, "date") && !containsWord(words, "day") {
		return "", false
	}
	verb := "is"
	if label == "Yesterday" {
		verb = "was"
	}
	return fmt.Sprintf("%s %s %s.", label, verb, dateLabel(target)), true
}

// offsetResponse answers "what date is it in 3 days" style questions.
func offsetResponse(words []string, now time.Time) (string, bool) {
	for i, w := range words {
		if w != "in" || i+2 >= len(words) {
			continue
		}
		n, ok := parseCount(words[i+1])
		if !ok {
			continue
		}
		unit := words[i+2]
		var target time.Time
		switch unit {
		case "day", "days":
			target = now.AddDate(0, 0, n)
		case "week", "weeks":
			target = now.AddDate(0, 0, n*7)
		case "month", "months":
			target = now.AddDate(0, n, 0)
		default:
			continue
		}
		if !isQuestionStart(words) && !containsWord(words, "date") && !containsWord(words, "day") {
			continue
		}
		return fmt.Sprintf("In %d %s it will be %s.", n, unit, dateLabel(target)), true
	}
	return "", false
}

// dateQuestionAt computes a deterministic answer for date-math questions,
// or ("", false) if the phrase doesn't match a known pattern.
func dateQuestionAt(t string, now time.Time) (string, bool) {
	t = normalizePhrase(t)
	if t == "" {
		return "", false
	}
	words := strings.Fields(t)
	if resp, ok := specificDateResponse(words, now); ok {
		return resp, true
	}
	if resp, ok := weekdayOffsetResponse(words, now); ok {
		return resp, true
	}
	if resp, ok := relativeDayResponse(words, now); ok {
		return resp, true
	}
	return offsetResponse(words, now)
}

// timeResponse returns the localized answer to a time/date question, or
// ("", false) if the phrase is not a time question. lang is the configured
// STT language code (e.g. "en-US"); the two-letter prefix selects the locale,
// falling back to English patterns for any other language.
func timeResponse(t, lang string) (string, bool) {
	return timeResponseAt(t, lang, time.Now())
}

// timeResponseAt is timeResponse against an explicit "now" (used for
// "in <place>" overrides that name a timezone).
func timeResponseAt(t, lang string, now time.Time) (string, bool) {
	t = strings.ToLower(strings.TrimSpace(t))
	t = strings.TrimRight(t, ".!?")

	prefix := "en"
	if lang != "" {
		if p := strings.ToLower(strings.SplitN(lang, "-", 2)[0]); p != "" {
			prefix = p
		}
	}
	loc, ok := timeLocales[prefix]
	if !ok && prefix == "nt" {
		// this project ships the Dutch locale as "nt-NL"
		loc, ok = timeLocales["nl"]
	}
	if !ok {
		loc = timeLocales["en"]
	}
	if loc.patterns[t] {
		return loc.format(now), true
	}
	// English phrases always count, since STT output language can differ
	// from the configured one.
	if en := timeLocales["en"]; en.patterns[t] {
		return en.format(now), true
	}
	// deterministic date arithmetic ("what's the date next monday?",
	// "is december 25 a friday?"); unmatched phrasings fall through to the
	// LLM, which is anchored with today's date in ttr.CreateAIReq.
	if resp, ok := dateQuestionAt(t, now); ok {
		return resp, true
	}
	return "", false
}

// splitPlace strips a trailing " in <place>" override (one to three words)
// from a phrase and resolves it via sysloc. Returns the remaining phrase.
func splitPlace(t string) (string, sysloc.Place, bool) {
	words := strings.Fields(strings.ToLower(strings.TrimSpace(t)))
	for n := 3; n >= 1; n-- {
		if len(words) <= n+1 {
			continue
		}
		cut := len(words) - n
		if words[cut-1] != "in" {
			continue
		}
		name := strings.Join(words[cut:], " ")
		if p, ok := sysloc.LookupPlace(name); ok {
			return strings.Join(words[:cut-1], " "), p, true
		}
	}
	return t, sysloc.Place{}, false
}

func handleTime(t, esn string) bool {
	// default: answer for the host's location (OS timezone); a trailing
	// "in <place>" overrides it when the place names a timezone.
	phrase, place, hasPlace := splitPlace(t)
	now := time.Now()
	if hasPlace && place.Zone != "" {
		if loc, err := time.LoadLocation(place.Zone); err == nil {
			now = now.In(loc)
		}
	}
	resp, ok := timeResponseAt(phrase, vars.Config().STT.Language, now)
	if !ok {
		return false
	}
	logger.Println("Assistant: answering time question from server clock for " + esn)
	speak(esn, resp)
	return true
}
