package assistant

import (
	"strings"
	"testing"
	"time"
)

func TestTimeResponseMatches(t *testing.T) {
	phrases := []string{
		"what time is it",
		"whats the time",
		"what's the time?",
		"tell me the time!",
		"what day is it",
		"what day is it today",
		"whats the date",
		"what's todays date",
		"current time",
	}
	for _, p := range phrases {
		resp, ok := timeResponse(p, "en-US")
		if !ok {
			t.Errorf("timeResponse(%q) not matched", p)
			continue
		}
		if !strings.Contains(resp, "It's") {
			t.Errorf("timeResponse(%q) = %q, missing expected prefix", p, resp)
		}
	}
}

func TestTimeResponseLocalized(t *testing.T) {
	cases := []struct {
		lang   string
		phrase string
		want   string // substring expected in the answer
	}{
		{"de-DE", "wie spat ist es", "Uhr"},
		{"es-ES", "que hora es", "Son las"},
		{"fr-FR", "quelle heure est il", "Il est"},
		{"it-IT", "che ora e", "Sono le"},
		{"nl-NL", "hoe laat is het", "Het is"},
		{"nt-NL", "hoe laat is het", "Het is"},
		{"pl-PL", "ktora jest godzina", "Jest"},
		{"pt-BR", "que horas sao", "São"},
		{"ru-RU", "который час", "Сейчас"},
		{"tr-TR", "saat kac", "Saat"},
		{"uk-UA", "котра година", "Зараз"},
		{"vi-VN", "mấy giờ rồi", "Bây giờ là"},
		{"zh-CN", "现在几点", "现在是"},
		{"ko-KR", "지금 몇 시예요", "현재 시각은"},
		// unknown language falls back to English patterns
		{"sv-SE", "what time is it", "It's"},
	}
	for _, c := range cases {
		resp, ok := timeResponse(c.phrase, c.lang)
		if !ok {
			t.Errorf("timeResponse(%q, %q) not matched", c.phrase, c.lang)
			continue
		}
		if !strings.Contains(resp, c.want) {
			t.Errorf("timeResponse(%q, %q) = %q, does not contain %q", c.phrase, c.lang, resp, c.want)
		}
	}
}

func TestTimeResponseNoFalsePositives(t *testing.T) {
	other := []string{
		"",
		"set a timer for 10 minutes",
		"what time does the store open",
		"how are you doing today",
		"play some music",
	}
	for _, p := range other {
		if resp, ok := timeResponse(p, "en-US"); ok {
			t.Errorf("timeResponse(%q) should not match, got %q", p, resp)
		}
	}
}

func TestDateQuestionAt(t *testing.T) {
	// fixed anchor: Wednesday, December 23, 2026, 15:05 UTC
	now := time.Date(2026, time.December, 23, 15, 5, 0, 0, time.UTC)
	cases := []struct {
		phrase string
		want   string
	}{
		{"what's the date next monday", "Next Monday is December 28, 2026."},
		{"what day is next monday", "Next Monday is December 28, 2026."},
		{"when is next tuesday", "Next Tuesday is December 29, 2026."},
		{"what day is last friday", "Last Friday was December 18, 2026."},
		{"what's the date this wednesday", "This Wednesday is December 23, 2026."},
		{"what's the date tomorrow", "Tomorrow is Thursday, December 24, 2026."},
		{"what day is yesterday", "Yesterday was Tuesday, December 22, 2026."},
		{"what's the date the day after tomorrow", "The day after tomorrow is Friday, December 25, 2026."},
		{"what's the date in 3 days", "In 3 days it will be Saturday, December 26, 2026."},
		{"what day will it be in two weeks", "In 2 weeks it will be Wednesday, January 6, 2027."},
		{"is december 25 a friday", "Yes, December 25, 2026 is a Friday."},
		{"is december 24 a friday", "No, December 24, 2026 is a Thursday."},
		{"does december 25 fall on a friday", "Yes, December 25, 2026 is a Friday."},
		{"what day is december 25", "December 25, 2026 is a Friday."},
		{"what day is 25 december", "December 25, 2026 is a Friday."},
		{"what day is dec 25th", "December 25, 2026 is a Friday."},
		{"what is the date of the 25th of december", "December 25, 2026 is a Friday."},
		// year rolls over when this year's occurrence has passed
		// (Jan 1, 2026 was a Thursday; 2026 is not a leap year, so Jan 1, 2027 is a Friday)
		{"is january 1 a friday", "Yes, January 1, 2027 is a Friday."},
	}
	for _, c := range cases {
		got, ok := dateQuestionAt(c.phrase, now)
		if !ok {
			t.Errorf("dateQuestionAt(%q) not matched", c.phrase)
			continue
		}
		if got != c.want {
			t.Errorf("dateQuestionAt(%q) = %q, want %q", c.phrase, got, c.want)
		}
	}
}

func TestDateQuestionNoFalsePositives(t *testing.T) {
	now := time.Date(2026, time.December, 23, 15, 5, 0, 0, time.UTC)
	other := []string{
		"",
		"next monday", // bare statement, not a question
		"what time does the store open",
		"play some music",
		"set a timer for 10 minutes",
		"remind me to call tomorrow",
		"how are you doing today",
		"is february 30 a monday", // invalid date must not normalize silently
	}
	for _, p := range other {
		if resp, ok := dateQuestionAt(p, now); ok {
			t.Errorf("dateQuestionAt(%q) should not match, got %q", p, resp)
		}
	}
}

func TestTimeFormatDeterministic(t *testing.T) {
	// 2026-12-23 is a Wednesday; check the en formatter directly.
	fixed := time.Date(2026, time.December, 23, 15, 5, 0, 0, time.UTC)
	got := timeLocales["en"].format(fixed)
	want := "It's 3:05 PM on Wednesday, December 23, 2026."
	if got != want {
		t.Errorf("en format = %q, want %q", got, want)
	}

	fixedNight := time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC)
	got = timeLocales["en"].format(fixedNight)
	want = "It's 12:00 AM on Friday, January 2, 2026."
	if got != want {
		t.Errorf("en midnight format = %q, want %q", got, want)
	}
}
