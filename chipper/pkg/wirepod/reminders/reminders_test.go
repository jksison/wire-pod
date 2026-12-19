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

	// ack cancels everything
	spoken = nil
	if !HandleText(esn, "thanks") {
		t.Fatal("thanks not handled with pending reminders")
	}
	if len(spoken) != 1 || !strings.Contains(spoken[0], "You're welcome") {
		t.Fatalf("bad ack output: %v", spoken)
	}

	// after cancel, "thanks" passes through again
	if HandleText(esn, "thanks") {
		t.Fatal("thanks should pass through after cancel")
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
	pendCount := len(pending())
	mu.Unlock()
	if pendCount != 0 {
		t.Fatalf("expected 0 pending, got %d", pendCount)
	}
	_ = time.Now()
}
