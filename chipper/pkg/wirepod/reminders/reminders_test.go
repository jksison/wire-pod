package reminders

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

func TestHandleTextFlow(t *testing.T) {
	vars.RemindersPath = filepath.Join(t.TempDir(), "reminders.json")
	loaded = false
	reminders = nil
	nextID = 0
	missedDone = false
	var spoken []string
	Speak = func(esn, text string) error {
		spoken = append(spoken, text)
		return nil
	}
	defer func() { Speak = nil }()

	esn := "TESTBOT"

	// no pending reminders: "thanks" must pass through
	if HandleText(esn, "thanks") {
		t.Fatal("thanks should not be handled with nothing pending")
	}

	// unrelated text passes through
	if HandleText(esn, "what is the meaning of life") {
		t.Fatal("unrelated text should pass through")
	}

	// add an alarm
	if !HandleText(esn, "wake me up at 7") {
		t.Fatal("alarm phrase not handled")
	}
	if len(spoken) != 1 || !strings.Contains(spoken[0], "Got it") {
		t.Fatalf("expected confirmation, got %v", spoken)
	}

	// add a reminder with message
	if !HandleText(esn, "remind me to take my meds in 20 minutes") {
		t.Fatal("reminder phrase not handled")
	}

	// list shows both (with trailing question mark from STT punctuation)
	spoken = nil
	if !HandleText(esn, "what are my reminders?") {
		t.Fatal("list phrase not handled")
	}
	if len(spoken) != 1 || !strings.Contains(spoken[0], "take my meds") || !strings.Contains(spoken[0], "7:00") {
		t.Fatalf("bad list output: %v", spoken)
	}

	// casual acks no longer cancel anything and always pass through
	if HandleText(esn, "thanks") {
		t.Fatal("thanks should pass through — acks must not cancel")
	}

	// both reminders are still pending after the ack attempt
	mu.Lock()
	pendCount := len(pending())
	mu.Unlock()
	if pendCount != 2 {
		t.Fatalf("ack must not cancel reminders, pending=%d", pendCount)
	}

	// selective cancel by message content: only the meds reminder goes
	spoken = nil
	if !HandleText(esn, "cancel the reminder about take my meds") {
		t.Fatal("selective cancel not handled")
	}
	if len(spoken) != 1 || !strings.Contains(strings.ToLower(spoken[0]), "cancelled") {
		t.Fatalf("bad cancel output: %v", spoken)
	}
	mu.Lock()
	pendCount = len(pending())
	mu.Unlock()
	if pendCount != 1 {
		t.Fatalf("only the matching reminder should be cancelled, pending=%d", pendCount)
	}

	// selective cancel by time: removes the 7:00 alarm
	spoken = nil
	if !HandleText(esn, "cancel the alarm at 7") {
		t.Fatal("time-based cancel not handled")
	}
	mu.Lock()
	pendCount = len(pending())
	mu.Unlock()
	if pendCount != 0 {
		t.Fatalf("expected 0 pending, got %d", pendCount)
	}

	// bad time phrasing gets a spoken apology
	spoken = nil
	if !HandleText(esn, "remind me atbanana") {
		t.Fatal("bad time phrase should still be handled (with apology)")
	}
	if len(spoken) != 1 || !strings.Contains(spoken[0], "couldn't understand") {
		t.Fatalf("expected apology, got %v", spoken)
	}

	// persistence: nothing pending was saved as done+pending mix correctly
	mu.Lock()
	pendCount = len(pending())
	mu.Unlock()
	if pendCount != 0 {
		t.Fatalf("expected 0 pending, got %d", pendCount)
	}
	_ = time.Now()
}
