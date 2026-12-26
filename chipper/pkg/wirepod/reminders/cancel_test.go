package reminders

import (
	"sort"
	"strings"
	"testing"
	"time"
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
	// Order is not asserted: the pending list is canonically ordered by next fire
	// time, which depends on when the test runs.
	sort.Strings(texts)
	if len(texts) != 2 || texts[0] != "" || texts[1] != "walk the dog" {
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

// --- 002-a: positional and kind-aware cancellation -------------------------

func TestParseOrdinalAndKindSelectors(t *testing.T) {
	cases := []struct {
		text    string
		ok      bool
		kind    string
		ordinal int
		hour    int
	}{
		{"cancel the third reminder", true, "reminder", 3, -1},
		{"cancel number 2", true, "", 2, -1},
		{"cancel the 2nd one", true, "", 2, -1},
		{"cancel the last alarm", true, "alarm", ordinalLast, -1},
		// a named kind is not by itself a target (f0a0ca1 policy)
		{"cancel my alarm", false, "alarm", 0, -1},
		{"cancel my reminders and alarms", false, "", 0, -1},
		// kind combined with a time IS a target, and must not sweep other kinds
		{"cancel the alarm at 7", true, "alarm", 0, 7},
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
		if sel.kind != c.kind || sel.ordinal != c.ordinal || sel.hour != c.hour {
			t.Errorf("parseCancelSelectors(%q) = kind=%q ordinal=%d hour=%d, want %q/%d/%d",
				c.text, sel.kind, sel.ordinal, sel.hour, c.kind, c.ordinal, c.hour)
		}
	}
}

func TestCancelByPosition(t *testing.T) {
	resetStore(t)
	esn := "TESTBOT"

	// three items; NextFire ordering is the canonical index order
	add(esn, "third thing", time.Now().Add(3*time.Hour), false, false)
	add(esn, "first thing", time.Now().Add(time.Hour), false, false)
	add(esn, "second thing", time.Now().Add(2*time.Hour), false, false)

	// "cancel number 2" removes the middle one and nothing else
	resetStoreSpoken(t)
	if !HandleText(esn, "cancel number 2") {
		t.Fatal("positional cancel not handled")
	}
	mu.Lock()
	var left []string
	for _, r := range pending() {
		left = append(left, r.Text)
	}
	mu.Unlock()
	sort.Strings(left)
	if len(left) != 2 || left[0] != "first thing" || left[1] != "third thing" {
		t.Fatalf("cancel number 2 removed the wrong item: %q", left)
	}

	// an out-of-range position says so and changes nothing
	resetStoreSpoken(t)
	if !HandleText(esn, "cancel the last one") {
		t.Fatal("last-one cancel not handled")
	}
	mu.Lock()
	count := len(pending())
	mu.Unlock()
	if count != 1 {
		t.Fatalf("cancel the last one should remove exactly one, pending=%d", count)
	}

	outOfRange := resetStoreSpoken(t)
	HandleText(esn, "cancel number 9")
	if len(*outOfRange) != 1 || !strings.Contains((*outOfRange)[0], "no number 9") {
		t.Fatalf("expected an out-of-range explanation, got %v", *outOfRange)
	}
	mu.Lock()
	count = len(pending())
	mu.Unlock()
	if count != 1 {
		t.Fatalf("out-of-range cancel must not remove anything, pending=%d", count)
	}
}

// A reminder said without a message used to be stored with empty text, which
// made it announce and list as an alarm — indistinguishable from a real alarm,
// repeating every 5 minutes, and impossible to cancel by name.
func TestMessagelessReminderIsAThinkableReminder(t *testing.T) {
	resetStore(t)
	esn := "TESTBOT"

	if !HandleText(esn, "remind me in 5 minutes") {
		t.Fatal("reminder not created")
	}

	mu.Lock()
	var r Reminder
	for _, x := range pending() {
		r = x
	}
	mu.Unlock()
	if kindOf(r) != "reminder" {
		t.Fatalf("message-less reminder should be kind=reminder, got %q", kindOf(r))
	}
	if msg := fireMessage(r); strings.Contains(msg, "Wake up") {
		t.Fatalf("must not use alarm wording, got %q", msg)
	}
	if desc := describeReminder(r); !strings.Contains(desc, "reminder") {
		t.Fatalf("must be listed as a reminder, got %q", desc)
	}

	// and it is cancellable by name while it is the only pending item
	resetStoreSpoken(t)
	if !HandleText(esn, "cancel the reminder") {
		t.Fatal("cancel not handled")
	}
	mu.Lock()
	count := len(pending())
	mu.Unlock()
	if count != 0 {
		t.Fatalf("the sole pending reminder should be cancellable, pending=%d", count)
	}
}

// Naming a kind alongside a time must not sweep other kinds that share it.
func TestKindSelectorPreventsOverCancel(t *testing.T) {
	resetStore(t)
	esn := "TESTBOT"

	due := time.Now().Add(24 * time.Hour)
	due = time.Date(due.Year(), due.Month(), due.Day(), 7, 0, 0, 0, due.Location())
	add(esn, "standup prep", due, false, false) // a 7:00 reminder
	add(esn, "", due, true, false)              // a 7:00 alarm

	resetStoreSpoken(t)
	if !HandleText(esn, "cancel the alarm at 7") {
		t.Fatal("cancel not handled")
	}
	mu.Lock()
	left := pending()
	mu.Unlock()
	if len(left) != 1 || left[0].Text != "standup prep" {
		t.Fatalf("a kind-qualified cancel must spare other kinds, left=%+v", left)
	}
}

func TestListIsNumberedAndChronological(t *testing.T) {
	resetStore(t)
	esn := "TESTBOT"

	now := time.Now()
	add(esn, "later thing", now.Add(3*time.Hour), false, false)
	add(esn, "sooner thing", now.Add(time.Hour), false, false)

	spoken := resetStoreSpoken(t)
	if !HandleText(esn, "what are my reminders") {
		t.Fatal("list not handled")
	}
	if len(*spoken) != 1 {
		t.Fatalf("expected one utterance, got %v", *spoken)
	}
	out := (*spoken)[0]
	if !strings.Contains(out, "number first, sooner thing") {
		t.Fatalf("list should be numbered and chronological: %q", out)
	}
}

// --- 002-b: the surface the web UI talks to --------------------------------

func TestListItemsAndCancelByID(t *testing.T) {
	resetStore(t)
	esn := "TESTBOT"

	now := time.Now()
	add(esn, "later thing", now.Add(3*time.Hour), false, false)
	add(esn, "alarm thing", now.Add(time.Hour), true, false)

	items := ListItems()
	if len(items) != 2 {
		t.Fatalf("expected 2 pending items, got %d", len(items))
	}
	// canonical order: soonest first. An alarm is described by its time, never
	// by a message, so the summary reads as an alarm.
	if !items[0].IsAlarm || !strings.Contains(items[0].Summary, "alarm at") {
		t.Fatalf("expected the soonest item (an alarm) first, got %+v", items[0])
	}
	if !items[0].IsAlarm {
		t.Fatal("alarm flag should survive to the wire view")
	}

	target := items[0].ID
	summary, ok := CancelByID(target)
	if !ok || summary == "" {
		t.Fatalf("CancelByID(%d) = %q,%v", target, summary, ok)
	}
	if len(ListItems()) != 1 {
		t.Fatal("CancelByID should remove exactly one item")
	}
	if _, ok := CancelByID(target); ok {
		t.Fatal("cancelling the same id twice must report not-found")
	}
	if _, ok := CancelByID(99999); ok {
		t.Fatal("unknown id must report not-found")
	}
}

func TestListItemsEmptyIsNotAnError(t *testing.T) {
	resetStore(t)
	items := ListItems()
	if items == nil || len(items) != 0 {
		t.Fatalf("empty store should list nothing, got %+v", items)
	}
}

func TestCancelAllClearsEverything(t *testing.T) {
	resetStore(t)
	esn := "TESTBOT"

	add(esn, "one", time.Now().Add(time.Hour), false, false)
	add(esn, "", time.Now().Add(2*time.Hour), true, false)
	HandleText(esn, "wake me up every weekday at 7") // recurring

	if n := CancelAll(); n != 3 {
		t.Fatalf("CancelAll removed %d, want 3", n)
	}
	if left := ListItems(); len(left) != 0 {
		t.Fatalf("CancelAll should clear the store, left=%+v", left)
	}
	// and it is idempotent
	if n := CancelAll(); n != 0 {
		t.Fatalf("CancelAll on an empty store removed %d", n)
	}
}

// Cancelling through the API must not disturb voice behaviour.
func TestVoiceCancelStillSelectiveAfterAPIUse(t *testing.T) {
	resetStore(t)
	esn := "TESTBOT"

	add(esn, "keep me", time.Now().Add(time.Hour), false, false)
	add(esn, "", time.Now().Add(2*time.Hour), true, false)

	resetStoreSpoken(t)
	if !HandleText(esn, "cancel my reminders") {
		t.Fatal("bulk cancel phrase should be handled with guidance")
	}
	// an unnamed bulk phrase with two items pending must still be refused
	if len(ListItems()) != 2 {
		t.Fatalf("voice bulk cancel must stay selective, left=%d", len(ListItems()))
	}
}

// "cancel the third alarm" counts alarms, not list slots, so it can never
// remove a different kind than the one that was asked for.
func TestOrdinalCountsWithinNamedKind(t *testing.T) {
	resetStore(t)
	esn := "TESTBOT"

	now := time.Now()
	add(esn, "reminder one", now.Add(60*time.Minute), false, false)
	add(esn, "", now.Add(120*time.Minute), true, false) // 1st alarm
	add(esn, "reminder two", now.Add(180*time.Minute), false, false)
	add(esn, "", now.Add(240*time.Minute), true, false) // 2nd alarm

	resetStoreSpoken(t)
	if !HandleText(esn, "cancel the second alarm") {
		t.Fatal("ordinal cancel not handled")
	}
	items := ListItems()
	if len(items) != 3 {
		t.Fatalf("only one alarm should be gone, left=%d", len(items))
	}
	var alarms []Item
	for _, it := range items {
		if it.IsAlarm {
			alarms = append(alarms, it)
		}
	}
	// the earlier alarm must survive; the later one was the one asked for
	if len(alarms) != 1 || !alarms[0].NextFire.Equal(now.Add(120*time.Minute)) {
		t.Fatalf("the second alarm should have been cancelled, alarms=%+v", alarms)
	}

	// an ordinal past the end of that kind says so and removes nothing
	said := resetStoreSpoken(t)
	HandleText(esn, "cancel the third alarm")
	if len(*said) != 1 || !strings.Contains((*said)[0], "no number 3") {
		t.Fatalf("expected an explanation, got %v", *said)
	}
	if len(ListItems()) != 3 {
		t.Fatal("an out-of-range ordinal must not remove anything")
	}
}

// A phrase with no kind word still has to name what it removed ("2 s." was a bug).
func TestPluralCancelNamesTheKind(t *testing.T) {
	resetStore(t)
	esn := "TESTBOT"

	base := time.Now().Add(24 * time.Hour)
	base = time.Date(base.Year(), base.Month(), base.Day(), 7, 0, 0, 0, base.Location())
	add(esn, "one", base, false, false)
	add(esn, "two", base, false, false)

	spoken := resetStoreSpoken(t)
	if !HandleText(esn, "cancel at 7") {
		t.Fatal("cancel not handled")
	}
	if len(*spoken) != 1 || (*spoken)[0] != "Done, I cancelled 2 reminders." {
		t.Fatalf("plural confirmation should name the kind, got %v", *spoken)
	}
}
