package reminders

import (
	"strings"
	"testing"
	"time"
)

func TestParseRecurringAlarm(t *testing.T) {
	cases := []struct {
		text  string
		recur string
		hour  int
		min   int
		ok    bool
	}{
		{"wake me up every weekday at 7", "weekdays", 7, 0, true},
		{"wake me every day at 6:30 am", "daily", 6, 30, true},
		{"every monday at 8 pm set an alarm", "mon", 20, 0, true},
		{"alarm every saturday at 9", "sat", 9, 0, true},
		{"wake me up every weekend at 10", "weekends", 10, 0, true},
		{"every tunday at 7", "", 0, 0, false},        // unknown day
		{"wake me up every weekday", "", 0, 0, false}, // no time given
	}
	for _, c := range cases {
		recur, hour, min, ok := ParseRecurringAlarm(c.text)
		if ok != c.ok {
			t.Errorf("ParseRecurringAlarm(%q) ok=%v, want %v", c.text, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if recur != c.recur || hour != c.hour || min != c.min {
			t.Errorf("ParseRecurringAlarm(%q) = (%q,%d,%d), want (%q,%d,%d)",
				c.text, recur, hour, min, c.recur, c.hour, c.min)
		}
	}
}

func TestNextRecur(t *testing.T) {
	// Monday 2025-01-06 07:00 local
	mon := time.Date(2025, 1, 6, 7, 0, 0, 0, time.Local)

	cases := []struct {
		name  string
		from  time.Time
		recur string
		want  time.Time
	}{
		{"daily rolls to tomorrow", mon, "daily", time.Date(2025, 1, 7, 7, 0, 0, 0, time.Local)},
		{"weekdays from monday rolls one day", mon, "weekdays", time.Date(2025, 1, 7, 7, 0, 0, 0, time.Local)},
		{"weekdays from friday jumps to monday",
			time.Date(2025, 1, 10, 7, 0, 0, 0, time.Local), "weekdays",
			time.Date(2025, 1, 13, 7, 0, 0, 0, time.Local)},
		{"weekends from wednesday jumps to saturday", mon, "weekends",
			time.Date(2025, 1, 11, 7, 0, 0, 0, time.Local)},
		{"named day from same weekday rolls a week", mon, "mon",
			time.Date(2025, 1, 13, 7, 0, 0, 0, time.Local)},
		{"named day rolls to next match",
			time.Date(2025, 1, 6, 7, 0, 0, 0, time.Local), "wed",
			time.Date(2025, 1, 8, 7, 0, 0, 0, time.Local)},
	}
	for _, c := range cases {
		got := NextRecur(c.from, 7, 0, c.recur)
		if !got.Equal(c.want) {
			t.Errorf("%s: NextRecur(%v, %q) = %v, want %v", c.name, c.from.Format(time.RFC3339), c.recur, got, c.want)
		}
	}
}

func TestRecurringAlarmFlow(t *testing.T) {
	spoken := resetStore(t)
	esn := "TESTBOT"

	if !HandleText(esn, "wake me up every weekday at 7") {
		t.Fatal("recurring alarm phrase not handled")
	}
	conf := strings.ToLower((*spoken)[0])
	if len(*spoken) != 1 || !strings.Contains(conf, "wake you every weekday at 7:00 am") {
		t.Fatalf("expected grammatical 'wake you every weekday' confirmation, got %v", *spoken)
	}

	mu.Lock()
	var r *Reminder
	for i := range reminders {
		r = &reminders[i]
	}
	recur := ""
	if r != nil {
		recur = r.Recur
	}
	mu.Unlock()
	if recur != "weekdays" {
		t.Fatalf("expected stored recurrence 'weekdays', got %q", recur)
	}

	// listing mentions the recurring alarm
	*spoken = nil
	if !HandleText(esn, "what are my reminders?") {
		t.Fatal("list phrase not handled")
	}
	if len(*spoken) != 1 || !strings.Contains(strings.ToLower((*spoken)[0]), "every weekday") {
		t.Fatalf("bad list output: %v", *spoken)
	}
}

func TestRecurringFiresAndReschedules(t *testing.T) {
	spoken := resetStore(t)
	esn := "TESTBOT"

	// a daily 7:00 alarm whose occurrence is due
	due := time.Now().AddDate(0, 0, -1)
	due = time.Date(due.Year(), due.Month(), due.Day(), 7, 0, 0, 0, due.Location())
	add(esn, "", due, true, false)
	mu.Lock()
	reminders[0].Recur = "daily"
	mu.Unlock()

	// missedDone=true simulates a scheduler that already did its boot pass;
	// a due occurrence now fires normally
	missedDone = true
	processDue()

	if len(*spoken) != 1 || !strings.Contains(strings.ToLower((*spoken)[0]), "wake up") {
		t.Fatalf("expected alarm announcement, got %v", *spoken)
	}
	mu.Lock()
	r := reminders[0]
	mu.Unlock()
	if r.Done {
		t.Fatal("recurring alarm must not finish after firing")
	}
	if !r.NextFire.After(time.Now()) {
		t.Fatalf("recurring alarm should reschedule into the future, NextFire=%v", r.NextFire)
	}
}

func TestMissedRecurringIsRescheduledSilently(t *testing.T) {
	spoken := resetStore(t)

	// weekday alarm whose next fire was missed while powered off
	add("TESTBOT", "", time.Now().Add(-72*time.Hour), true, false)
	mu.Lock()
	reminders[0].Recur = "weekdays"
	mu.Unlock()

	missedDone = false
	processDue()

	if len(*spoken) != 0 {
		t.Fatalf("missed recurring alarm should not be announced, got %v", *spoken)
	}
	mu.Lock()
	r := reminders[0]
	mu.Unlock()
	if !r.NextFire.After(time.Now()) {
		t.Fatalf("missed recurring alarm should reschedule into the future, NextFire=%v", r.NextFire)
	}
}

func TestRecurringCancelSafety(t *testing.T) {
	resetStore(t)
	esn := "TESTBOT"

	add(esn, "", time.Now().Add(time.Hour), true, false)
	mu.Lock()
	reminders[0].Recur = "daily"
	mu.Unlock()

	// "thanks" passes through and cancels nothing
	if HandleText(esn, "thanks") {
		t.Fatal("ack should pass through when only recurring alarms are pending")
	}

	// bulk "cancel my reminders" no longer wipes anything; it asks for a target
	if !HandleText(esn, "cancel my reminders") {
		t.Fatal("bulk cancel phrase should be handled with guidance")
	}
	mu.Lock()
	count := len(pending())
	mu.Unlock()
	if count != 1 {
		t.Fatalf("bulk cancel must not remove anything, pending=%d", count)
	}

	// selective recurring cancel still works
	if !HandleText(esn, "cancel my daily alarm") {
		t.Fatal("selective recurring cancel not handled")
	}
	mu.Lock()
	count = len(pending())
	mu.Unlock()
	if count != 0 {
		t.Fatalf("selective cancel should remove the recurring alarm, pending=%d", count)
	}
}
