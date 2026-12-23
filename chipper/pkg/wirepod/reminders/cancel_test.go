package reminders

import (
	"strings"
	"testing"
)

func TestParseCancelSelectors(t *testing.T) {
	cases := []struct {
		text   string
		ok     bool
		about  string
		hour   int
		minute int
		recur  string
	}{
		// no usable selector -> guidance instead of a blind cancel
		{"cancel", false, "", -1, -1, ""},
		{"cancel my reminders", false, "", -1, -1, ""},
		{"cancel my reminders and alarms", false, "", -1, -1, ""},
		// by message content
		{"cancel the reminder about the dentist", true, "dentist", -1, -1, ""},
		{"cancel the reminder about take my meds", true, "take my meds", -1, -1, ""},
		{"stop reminding me about the dishes", true, "dishes", -1, -1, ""},
		// by fire time
		{"cancel my 7 o'clock alarm", true, "", 7, 0, ""},
		{"cancel my 7 o\u2019clock alarm", true, "", 7, 0, ""},
		{"cancel the alarm at 7:30 pm", true, "", 19, 30, ""},
		{"cancel the 7 am reminder", true, "", 7, 0, ""},
		{"cancel my noon reminder", true, "", 12, 0, ""},
		{"cancel the timer at 7:23", true, "", 7, 23, ""},
		// combined content + time ("about the dentist at 7")
		{"cancel the reminder about the dentist at 7", true, "dentist", 7, 0, ""},
		// by recurrence
		{"cancel my weekday alarm", true, "", -1, -1, "weekdays"},
		{"cancel the daily alarm", true, "", -1, -1, "daily"},
		{"cancel every monday alarm", true, "", -1, -1, "mon"},
	}
	for _, c := range cases {
		sel, ok := parseCancelSelectors(c.text)
		if ok != c.ok {
			t.Errorf("parseCancelSelectors(%q) ok=%v, want %v", c.text, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if sel.about != c.about || sel.hour != c.hour || sel.minute != c.minute || sel.recur != c.recur {
			t.Errorf("parseCancelSelectors(%q) = %+v, want about=%q hour=%d minute=%d recur=%q",
				c.text, sel, c.about, c.hour, c.minute, c.recur)
		}
	}
}

func TestAboutMatches(t *testing.T) {
	if !aboutMatches("take my meds", "meds") {
		t.Error("plain substring should match")
	}
	if !aboutMatches("dentist appointment", "dentist") {
		t.Error("stored text containing the selector should match")
	}
	if !aboutMatches("dentist", "dentist appointment today") {
		t.Error("reverse containment should tolerate extra spoken words")
	}
	if aboutMatches("", "meds") {
		t.Error("timers/alarms carry no message and must not match content selectors")
	}
	// note: an empty selector meaning "any" is handled by matchCancel, which
	// only calls aboutMatches when sel.about is non-empty.
}

func TestSelectiveCancelFlow(t *testing.T) {
	spoken := resetStore(t)
	esn := "TESTBOT"

	if !HandleText(esn, "remind me to take my meds at 8") {
		t.Fatal("reminder not created")
	}
	if !HandleText(esn, "remind me to walk the dog at 10") {
		t.Fatal("reminder not created")
	}
	if !HandleText(esn, "set a timer for 5 minutes") {
		t.Fatal("timer not created")
	}

	// content cancel removes only the meds reminder; timer and dog survive
	*spoken = nil
	if !HandleText(esn, "cancel the reminder about meds") {
		t.Fatal("selective cancel not handled")
	}
	if len(*spoken) != 1 || !strings.Contains(strings.ToLower((*spoken)[0]), "cancelled") {
		t.Fatalf("bad cancel output: %v", *spoken)
	}
	mu.Lock()
	var texts []string
	for _, r := range pending() {
		texts = append(texts, r.Text)
	}
	mu.Unlock()
	if len(texts) != 2 || texts[0] != "walk the dog" || texts[1] != "" {
		t.Fatalf("wrong items survived: %q", texts)
	}

	// bulk phrases are refused with guidance and change nothing
	*spoken = nil
	if !HandleText(esn, "cancel my reminders") {
		t.Fatal("bulk cancel should be handled with guidance")
	}
	if len(*spoken) != 1 || !strings.Contains(strings.ToLower((*spoken)[0]), "which one") {
		t.Fatalf("expected guidance, got %v", *spoken)
	}

	// no match speaks a not-found and removes nothing
	*spoken = nil
	if !HandleText(esn, "cancel the reminder about taxes") {
		t.Fatal("no-match cancel should still be handled (with not-found)")
	}
	if len(*spoken) != 1 || !strings.Contains(strings.ToLower((*spoken)[0]), "couldn't find") {
		t.Fatalf("expected not-found, got %v", *spoken)
	}

	// quote the timer's announced time back to cancel it precisely
	var fireAt string
	mu.Lock()
	for _, r := range pending() {
		if r.IsTimer {
			fireAt = r.FireAt.Format("3:04 pm")
		}
	}
	mu.Unlock()
	if fireAt == "" {
		t.Fatal("timer should still be pending")
	}
	*spoken = nil
	if !HandleText(esn, "cancel the timer at "+fireAt) {
		t.Fatal("timer cancel not handled")
	}
	mu.Lock()
	count := len(pending())
	mu.Unlock()
	if count != 1 {
		t.Fatalf("only the timer should be gone, pending=%d", count)
	}
}

func TestCancelMultipleByAbout(t *testing.T) {
	resetStore(t)
	esn := "TESTBOT"

	if !HandleText(esn, "remind me to call mom at 9") {
		t.Fatal("reminder not created")
	}
	if !HandleText(esn, "remind me to call mom again at 11") {
		t.Fatal("reminder not created")
	}

	spoken := resetStoreSpoken(t)
	if !HandleText(esn, "cancel the reminder about call mom") {
		t.Fatal("selective cancel not handled")
	}
	if len(*spoken) != 1 || !strings.Contains((*spoken)[0], "2 reminders") {
		t.Fatalf("expected a plural count confirmation, got %v", *spoken)
	}
	mu.Lock()
	count := len(pending())
	mu.Unlock()
	if count != 0 {
		t.Fatalf("both matching reminders should be gone, pending=%d", count)
	}
}

// resetStoreSpoken is resetStore without recreating the store: it only swaps
// in a fresh spoken-capture channel for assertions on an existing setup.
func resetStoreSpoken(t *testing.T) *[]string {
	t.Helper()
	var spoken []string
	Speak = func(esn, text string) error {
		spoken = append(spoken, text)
		return nil
	}
	t.Cleanup(func() { Speak = nil })
	return &spoken
}
