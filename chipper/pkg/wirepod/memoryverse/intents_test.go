package memoryverse

import (
	"strings"
	"testing"
	"time"
)

func TestParse_NotMemoryVerse(t *testing.T) {
	// Phrases that must NOT be captured, including the fork's LLM-facts
	// memory commands and other wire-pod intents.
	other := []string{
		"remember that the door is locked",
		"what do you remember",
		"what do you know",
		"list my memories",
		"forget everything",
		"set a timer for 5 minutes",
		"remind me to call mom",
		"what time is it",
		"read me the news",
		"bible verse of the day", // no "memory verse" token
		"",
	}
	now := toronto(t, 2026, time.December, 23, 9, 0, 0)
	for _, p := range other {
		if _, ok := parseMemoryVersePhrase(p, now); ok {
			t.Errorf("parseMemoryVersePhrase(%q) should not match", p)
		}
	}
}

func TestParse_NewRequests(t *testing.T) {
	now := toronto(t, 2026, time.December, 23, 9, 0, 0)
	cases := []struct {
		phrase string
		tag    string
	}{
		{"memory verse", ""},
		{"Memory Verse!", ""},
		{"give me a memory verse", ""},
		{"read me a memory verse", ""},
		{"share another memory verse", ""},
		{"memory verse about hope", "hope"},
		{"memory verse about Hope", "hope"},
		{"a memory verse for courage", "courage"},
		{"give me a love memory verse", "love"},
		{"hope memory verse please", "hope"},
		{"memory verse about prayers", "prayer"}, // plural tolerated
		{"what is a memory verse about wisdom", "wisdom"},
	}
	for _, c := range cases {
		req, ok := parseMemoryVersePhrase(c.phrase, now)
		if !ok {
			t.Errorf("parseMemoryVersePhrase(%q) not recognized", c.phrase)
			continue
		}
		if req.Kind != kindNew {
			t.Errorf("parseMemoryVersePhrase(%q) kind = %d, want kindNew", c.phrase, req.Kind)
		}
		if req.Tag != c.tag {
			t.Errorf("parseMemoryVersePhrase(%q) tag = %q, want %q", c.phrase, req.Tag, c.tag)
		}
		if req.UnknownTag != "" {
			t.Errorf("parseMemoryVersePhrase(%q) unknownTag = %q, want none", c.phrase, req.UnknownTag)
		}
	}
}

func TestParse_UnknownCategory(t *testing.T) {
	now := toronto(t, 2026, time.December, 23, 9, 0, 0)
	req, ok := parseMemoryVersePhrase("memory verse about bananas", now)
	if !ok || req.Kind != kindNew {
		t.Fatalf("expected recognized new request, got %+v %v", req, ok)
	}
	if req.UnknownTag != "bananas" {
		t.Errorf("unknownTag = %q, want bananas", req.UnknownTag)
	}
	if req.Tag != "" {
		t.Errorf("tag should be empty for unknown category, got %q", req.Tag)
	}
}

func TestParse_Recall(t *testing.T) {
	now := toronto(t, 2026, time.December, 23, 9, 0, 0) // "today" = 2026-12-23 in Toronto

	cases := []struct {
		phrase string
		day    string
		label  string
	}{
		{"what memory verse did you read today", "2026-12-23", "today"},
		{"what memory verses did you read today?", "2026-12-23", "today"},
		{"which memory verses have you read", "2026-12-23", "today"}, // no date -> today
		{"what memory verses did you read yesterday", "2026-12-22", "yesterday"},
		{"what memory verse did you read on december 20", "2026-12-20", "December 20"},
		{"what memory verses did you read on dec 20th", "2026-12-20", "December 20"},
		{"what memory verses did you read on december 20, 2024", "", ""}, // problem: outside retention
	}
	for _, c := range cases {
		req, ok := parseMemoryVersePhrase(c.phrase, now)
		if !ok || req.Kind != kindRecall {
			t.Errorf("parseMemoryVersePhrase(%q) = %+v (ok=%v), want kindRecall", c.phrase, req, ok)
			continue
		}
		if c.day != "" {
			if req.Day != c.day {
				t.Errorf("parseMemoryVersePhrase(%q) day = %q, want %q", c.phrase, req.Day, c.day)
			}
			if c.label != "" && req.Label != c.label {
				t.Errorf("parseMemoryVersePhrase(%q) label = %q, want %q", c.phrase, req.Label, c.label)
			}
			if req.Problem != "" {
				t.Errorf("parseMemoryVersePhrase(%q) unexpected problem %q", c.phrase, req.Problem)
			}
		} else if req.Problem == "" {
			t.Errorf("parseMemoryVersePhrase(%q) expected a problem reply (outside retention)", c.phrase)
		}
	}
}

func TestParse_RecallDateResolution(t *testing.T) {
	// "march 15" said on Jan 10 resolves to the previous March, which is
	// outside the 60-day window -> problem, not a wrong-year recall.
	jan := toronto(t, 2027, time.January, 10, 9, 0, 0)
	req, ok := parseMemoryVersePhrase("what memory verses did you read on march 15", jan)
	if !ok || req.Kind != kindRecall {
		t.Fatalf("expected recall, got %+v %v", req, ok)
	}
	if req.Problem == "" {
		t.Errorf("expected outside-retention problem, got day=%q", req.Day)
	}
	if !strings.Contains(req.Problem, "60 days") {
		t.Errorf("problem should mention the retention window: %q", req.Problem)
	}

	// A month/day still inside the window resolves to the previous year
	// cleanly (december 20 said on jan 10 is ~3 weeks ago).
	req, _ = parseMemoryVersePhrase("what memory verses did you read on december 20", jan)
	if req.Problem != "" || req.Day != "2026-12-20" {
		t.Errorf("december 20 from 2027-01-10: day=%q problem=%q", req.Day, req.Problem)
	}

	// Most recent occurrence not in the future: said Dec 23, "december 25"
	// must resolve to last year (then fail retention), never this year.
	dec := toronto(t, 2026, time.December, 23, 9, 0, 0)
	req, _ = parseMemoryVersePhrase("what memory verses did you read on december 25", dec)
	if req.Problem == "" {
		t.Errorf("future month/day should resolve to the previous year and be rejected, got %q", req.Day)
	}

	// A date inside the window resolves cleanly.
	req, _ = parseMemoryVersePhrase("what memory verses did you read on december 1", dec)
	if req.Problem != "" || req.Day != "2026-12-01" {
		t.Errorf("december 1 from dec 23: day=%q problem=%q", req.Day, req.Problem)
	}
}

func TestParse_BadDates(t *testing.T) {
	now := toronto(t, 2026, time.December, 23, 9, 0, 0)
	for _, p := range []string{
		"what memory verses did you read on february 30",
		"what memory verses did you read on december 2025",
	} {
		req, ok := parseMemoryVersePhrase(p, now)
		if !ok || req.Problem == "" {
			t.Errorf("parseMemoryVersePhrase(%q) expected problem reply, got %+v", p, req)
		}
	}
	// A bare month is not a date attempt: recall defaults to today instead.
	req, _ := parseMemoryVersePhrase("what memory verses did you read in may", now)
	if req.Problem != "" || req.Day != "2026-12-23" {
		t.Errorf("bare month should be ignored: day=%q problem=%q", req.Day, req.Problem)
	}
}

func TestParse_ReadAloudAndFollowUp(t *testing.T) {
	now := toronto(t, 2026, time.December, 23, 9, 0, 0)
	req, ok := parseMemoryVersePhrase("read the memory verses from yesterday", now)
	if !ok || req.Kind != kindReadAloud || req.Day != "2026-12-22" {
		t.Errorf("read-aloud recall: %+v %v", req, ok)
	}
	req, _ = parseMemoryVersePhrase("read me the memory verse you read on december 20", now)
	if !ok || req.Kind != kindReadAloud || req.Day != "2026-12-20" {
		t.Errorf("read-aloud with 'you read': %+v %v", req, ok)
	}
	for _, p := range []string{"read them", "read the full text", "read those verses", "read it"} {
		req, ok := parseMemoryVersePhrase(p, now)
		if !ok || req.Kind != kindFollowUp {
			t.Errorf("follow-up %q: %+v %v", p, req, ok)
		}
	}
	// "read me a memory verse" is a NEW request, not a read-aloud recall
	req, _ = parseMemoryVersePhrase("read me a memory verse", now)
	if req.Kind != kindNew {
		t.Errorf("read me a memory verse should be kindNew, got %d", req.Kind)
	}
}

func TestParse_TimezoneBoundary(t *testing.T) {
	// 04:30 UTC on Dec 23 is 23:30 on Dec 22 in Toronto: "today" must be
	// the Toronto date, not the UTC date.
	utc := time.Date(2026, time.December, 23, 4, 30, 0, 0, time.UTC)
	req, ok := parseMemoryVersePhrase("what memory verse did you read today", utc)
	if !ok {
		t.Fatal("expected recall")
	}
	if req.Day != "2026-12-22" {
		t.Errorf("day = %q, want 2026-12-22 (Toronto date)", req.Day)
	}
	if req.Label != "today" {
		t.Errorf("label = %q, want today", req.Label)
	}
}
