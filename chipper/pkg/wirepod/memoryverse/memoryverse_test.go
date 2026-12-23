package memoryverse

import (
	"strings"
	"testing"
	"time"
)

type speakCapture struct {
	calls []string
	fail  bool
}

func (s *speakCapture) fn(esn, text string) error {
	s.calls = append(s.calls, text)
	if s.fail {
		return errFakeSpeech
	}
	return nil
}

func installSpeak(t *testing.T, cap *speakCapture) {
	t.Helper()
	orig := Speak
	Speak = cap.fn
	t.Cleanup(func() { Speak = orig })
}

var errFakeSpeech = fakeErr("robot unreachable")

type fakeErr string

func (e fakeErr) Error() string { return string(e) }

func TestHandle_EndToEnd_NewVerse(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)
	cap := &speakCapture{}
	installSpeak(t, cap)

	if !HandleText("esn-1", "memory verse") {
		t.Fatal("memory verse should be handled")
	}
	if len(cap.calls) != 1 {
		t.Fatalf("want 1 speech call, got %d", len(cap.calls))
	}
	// speaks reference (speech form) then the verse text
	if !strings.Contains(cap.calls[0], "verse") || !strings.Contains(cap.calls[0], ".") {
		t.Errorf("speech should contain a reference and text: %q", cap.calls[0])
	}
	readings := readingsForDay("2026-12-23")
	if len(readings) != 1 {
		t.Fatalf("want 1 recorded reading, got %d", len(readings))
	}
	if readings[0].Text == "" || readings[0].Reference == "" {
		t.Errorf("reading snapshot incomplete: %+v", readings[0])
	}

	// Second request the same day: a different verse, and the first is not
	// repeated.
	if !HandleText("esn-1", "give me another memory verse") {
		t.Fatal("second request should be handled")
	}
	readings = readingsForDay("2026-12-23")
	if len(readings) != 2 {
		t.Fatalf("want 2 readings, got %d", len(readings))
	}
	if readings[0].ID == readings[1].ID {
		t.Errorf("same verse read twice in one day: %s", readings[0].ID)
	}
}

func TestHandle_CategorizedAndExhaustion(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t,
		testVerse("hope-1", "Psalm 119:114", "Your word I have treasured.", "hope"),
		testVerse("love-1", "John 3:16", "For God so loved the world.", "love"),
	)
	cap := &speakCapture{}
	installSpeak(t, cap)

	if !HandleText("esn-1", "memory verse about hope") {
		t.Fatal("categorized request should be handled")
	}
	if len(readingsForDay("2026-12-23")) != 1 {
		t.Fatal("hope verse should be recorded")
	}
	// hope is now exhausted for the day
	cap.calls = nil
	if !HandleText("esn-1", "memory verse about hope") {
		t.Fatal("exhausted request should still be handled (with a spoken reply)")
	}
	if len(cap.calls) != 1 || !strings.Contains(cap.calls[0], "all the hope memory verses") {
		t.Errorf("expected exhaustion reply, got %v", cap.calls)
	}
	if len(readingsForDay("2026-12-23")) != 1 {
		t.Error("exhausted request must not record another reading")
	}
	// love is unaffected
	cap.calls = nil
	if !HandleText("esn-1", "give me a love memory verse") {
		t.Fatal("love request should be handled")
	}
	if len(readingsForDay("2026-12-23")) != 2 {
		t.Error("love verse should be recorded")
	}
}

func TestHandle_UnknownCategory(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)
	cap := &speakCapture{}
	installSpeak(t, cap)

	if !HandleText("esn-1", "memory verse about bananas") {
		t.Fatal("unknown category should be handled with guidance")
	}
	if len(cap.calls) != 1 || !strings.Contains(cap.calls[0], "bananas") || !strings.Contains(cap.calls[0], "hope") {
		t.Errorf("expected helpful category list, got %v", cap.calls)
	}
	if len(readingsForDay("2026-12-23")) != 0 {
		t.Error("unknown category must not read a verse")
	}
}

func TestHandle_NoTextLoaded(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	// A library where no verse has text yet (e.g. before a corpus import).
	replaceLibrary(t,
		testVerse("hope-1", "Psalm 119:114", "", "hope"),
		testVerse("love-1", "John 3:16", "", "love"),
	)
	cap := &speakCapture{}
	installSpeak(t, cap)

	if !HandleText("esn-1", "memory verse") {
		t.Fatal("should be handled")
	}
	if len(cap.calls) != 1 || !strings.Contains(cap.calls[0], "KJV") {
		t.Errorf("expected an import-guidance reply, got %v", cap.calls)
	}
	if len(readingsForDay("2026-12-23")) != 0 {
		t.Error("nothing may be recorded when the library has no text")
	}
}

func TestHandle_FailedSpeechRecordsNothing(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, testVerse("solo-1", "Psalm 27:14", "Wait for the LORD.", "hope"))
	cap := &speakCapture{fail: true}
	installSpeak(t, cap)

	if !HandleText("esn-1", "memory verse") {
		t.Fatal("phrase is handled even when speech fails")
	}
	if len(readingsForDay("2026-12-23")) != 0 {
		t.Error("failed speech must not record a reading")
	}
	if len(activeReservations()) != 0 {
		t.Error("failed speech must release the reservation")
	}
	// The verse is still available: a later successful request reads it.
	cap.fail = false
	cap.calls = nil
	if !HandleText("esn-1", "memory verse") {
		t.Fatal("retry should be handled")
	}
	if len(readingsForDay("2026-12-23")) != 1 {
		t.Error("retry should record the reading")
	}
	if !strings.Contains(cap.calls[0], "Psalm 27") {
		t.Errorf("retry should speak the same freed verse, got %v", cap.calls)
	}
}

func TestHandle_RecallAndFollowUp(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t,
		testVerse("hope-1", "Psalm 119:114", "Your word I have treasured.", "hope"),
		testVerse("hope-2", "Isaiah 40:31", "They who wait for the LORD shall renew their strength.", "hope"),
	)
	cap := &speakCapture{}
	installSpeak(t, cap)

	// Read two verses "yesterday" by pinning the clock a day back.
	yesterday := toronto(t, 2026, time.December, 22, 8, 0, 0)
	nowFn = func() time.Time { return yesterday }
	for i := 0; i < 2; i++ {
		if !HandleText("esn-1", "memory verse about hope") {
			t.Fatal("should be handled")
		}
	}
	nowFn = func() time.Time { return toronto(t, 2026, time.December, 23, 9, 0, 0) }

	// Recall yesterday: count + references, in spoken order.
	cap.calls = nil
	if !HandleText("esn-1", "what memory verses did you read yesterday?") {
		t.Fatal("recall should be handled")
	}
	if len(cap.calls) != 1 {
		t.Fatalf("want 1 recall reply, got %v", cap.calls)
	}
	reply := cap.calls[0]
	if !strings.Contains(reply, "two memory verses") {
		t.Errorf("reply should announce the count: %q", reply)
	}
	// References must be listed in the order they were actually spoken,
	// whatever random order selection picked.
	yesterdayReadings := readingsForDay("2026-12-22")
	if len(yesterdayReadings) != 2 {
		t.Fatalf("want 2 readings yesterday, got %d", len(yesterdayReadings))
	}
	first := strings.Index(reply, spokenReference(yesterdayReadings[0].Reference))
	second := strings.Index(reply, spokenReference(yesterdayReadings[1].Reference))
	if first < 0 || second < 0 || first > second {
		t.Errorf("references should be listed in spoken order (%q then %q): %q",
			spokenReference(yesterdayReadings[0].Reference), spokenReference(yesterdayReadings[1].Reference), reply)
	}

	// Follow-up reads the full text.
	cap.calls = nil
	if !HandleText("esn-1", "read them") {
		t.Fatal("follow-up should be handled after a recall")
	}
	if len(cap.calls) != 1 {
		t.Fatalf("want 1 full-text call, got %v", cap.calls)
	}
	if !strings.Contains(cap.calls[0], "Your word I have treasured.") ||
		!strings.Contains(cap.calls[0], "renew their strength.") {
		t.Errorf("full text missing from follow-up: %q", cap.calls[0])
	}

	// Explicit date recall works the same way.
	cap.calls = nil
	if !HandleText("esn-1", "what memory verse did you read on december 22") {
		t.Fatal("dated recall should be handled")
	}
	if !strings.Contains(cap.calls[0], "December 22") {
		t.Errorf("reply should name the date: %q", cap.calls[0])
	}
}

func TestHandle_RecallEmptyDay(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)
	cap := &speakCapture{}
	installSpeak(t, cap)

	if !HandleText("esn-1", "what memory verses did you read today?") {
		t.Fatal("recall should be handled")
	}
	if len(cap.calls) != 1 || !strings.Contains(cap.calls[0], "didn't read any") {
		t.Errorf("expected an empty-day reply, got %v", cap.calls)
	}
}

func TestHandle_RecallOutsideRetention(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)
	cap := &speakCapture{}
	installSpeak(t, cap)

	if !HandleText("esn-1", "what memory verses did you read on december 20, 2024?") {
		t.Fatal("dated recall should be handled")
	}
	if len(cap.calls) != 1 || !strings.Contains(cap.calls[0], "60 days") {
		t.Errorf("expected retention-window reply, got %v", cap.calls)
	}
}

func TestHandle_FollowUpWithoutRecallFallsThrough(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)
	cap := &speakCapture{}
	installSpeak(t, cap)

	if HandleText("esn-1", "read them") {
		t.Error("follow-up with no prior recall must fall through to other handlers")
	}
	if len(cap.calls) != 0 {
		t.Errorf("nothing should be spoken, got %v", cap.calls)
	}
}

func TestHandle_DoesNotHijackOtherCommands(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, readableLibrary()...)
	cap := &speakCapture{}
	installSpeak(t, cap)

	for _, p := range []string{
		"remember that the door is locked", // assistant LLM-facts memory
		"what do you remember",
		"set a timer for 5 minutes",
		"what time is it",
		"read me the news",
	} {
		if HandleText("esn-1", p) {
			t.Errorf("HandleText(%q) must not be handled by memoryverse", p)
		}
	}
	if len(cap.calls) != 0 {
		t.Errorf("nothing should be spoken, got %v", cap.calls)
	}
}

func TestHandle_ReadAloudWithDate(t *testing.T) {
	resetTest(t, toronto(t, 2026, time.December, 23, 9, 0, 0))
	replaceLibrary(t, testVerse("hope-1", "Psalm 119:114", "Your word I have treasured.", "hope"))
	cap := &speakCapture{}
	installSpeak(t, cap)

	nowFn = func() time.Time { return toronto(t, 2026, time.December, 22, 8, 0, 0) }
	HandleText("esn-1", "memory verse")
	nowFn = func() time.Time { return toronto(t, 2026, time.December, 23, 9, 0, 0) }

	cap.calls = nil
	if !HandleText("esn-1", "read the memory verses from yesterday") {
		t.Fatal("read-aloud recall should be handled")
	}
	if len(cap.calls) != 1 || !strings.Contains(cap.calls[0], "Your word I have treasured.") {
		t.Errorf("expected full text, got %v", cap.calls)
	}
}
