package reminders

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

func resetStore(t *testing.T) *[]string {
	t.Helper()
	vars.RemindersPath = filepath.Join(t.TempDir(), "reminders.json")
	mu.Lock()
	loaded, reminders, nextID, missedDone = false, nil, 1, false
	mu.Unlock()
	var spoken []string
	Speak = func(esn, text string) error {
		spoken = append(spoken, text)
		return nil
	}
	t.Cleanup(func() { Speak = nil })
	return &spoken
}

func TestParseWhenForDurations(t *testing.T) {
	now := time.Date(2025, 1, 6, 10, 0, 0, 0, time.Local)

	cases := []struct {
		text string
		want time.Duration
	}{
		{"set a timer for 10 minutes", 10 * time.Minute},
		{"set a timer for 5 mins", 5 * time.Minute},
		{"start a timer for two hours", 2 * time.Hour},
		{"set a timer for 30 seconds", 30 * time.Second},
		{"timer for an hour", time.Hour},
	}
	for _, c := range cases {
		got, ok := ParseWhen(c.text, now)
		if !ok {
			t.Errorf("ParseWhen(%q) returned not-ok", c.text)
			continue
		}
		if d := got.Sub(now); d != c.want {
			t.Errorf("ParseWhen(%q) = +%v, want +%v", c.text, d, c.want)
		}
	}
}

func TestTimerFlow(t *testing.T) {
	spoken := resetStore(t)
	esn := "TESTBOT"

	if HandleText(esn, "set a timer for 10 minutes") {
		// handled
	} else {
		t.Fatal("timer phrase not handled")
	}
	if len(*spoken) != 1 || !strings.Contains(strings.ToLower((*spoken)[0]), "timer") {
		t.Fatalf("expected timer confirmation, got %v", *spoken)
	}

	// list mentions the timer
	*spoken = nil
	if !HandleText(esn, "what are my reminders?") {
		t.Fatal("list phrase not handled")
	}
	if len(*spoken) != 1 || !strings.Contains(strings.ToLower((*spoken)[0]), "timer") {
		t.Fatalf("bad list output: %v", *spoken)
	}

	// unrelated text still passes through
	if HandleText(esn, "tell me a joke") {
		t.Fatal("unrelated text should pass through")
	}
}

func TestTimerFiresOnce(t *testing.T) {
	spoken := resetStore(t)
	esn := "TESTBOT"

	now := time.Now()
	add(esn, "", now.Add(-time.Second), false, true)

	missedDone = false
	processDue()

	if len(*spoken) != 1 || !strings.Contains(strings.ToLower((*spoken)[0]), "timer") {
		t.Fatalf("expected one timer announcement, got %v", *spoken)
	}
	mu.Lock()
	left := len(pending())
	mu.Unlock()
	if left != 0 {
		t.Fatal("timer should be finished after firing once")
	}

	// second tick: silent, nothing left to fire
	*spoken = nil
	processDue()
	if len(*spoken) != 0 {
		t.Fatalf("expected silence after timer fired, got %v", *spoken)
	}
}

// An unacknowledged one-shot nags every 5 minutes and gives up after 30: the
// window was widened to an hour once, which doubled how long a reminder the
// user could not name kept interrupting. Pinned so it cannot drift again.
func TestUnacknowledgedOneShotGivesUpAfter30Minutes(t *testing.T) {
	spoken := resetStore(t)
	esn := "TESTBOT"

	now := time.Now()
	add(esn, "stretch", now.Add(-29*time.Minute), false, false)
	mu.Lock()
	reminders[0].NextFire = now.Add(-time.Second)
	missedDone = true
	mu.Unlock()

	processDue() // still inside the window: it must still nag
	if len(*spoken) == 0 {
		t.Fatal("a reminder inside the 30-minute window should still announce")
	}

	mu.Lock()
	reminders[0].FireAt = now.Add(-31 * time.Minute)
	reminders[0].NextFire = now.Add(-time.Second)
	*spoken = nil
	mu.Unlock()

	processDue() // past the window: it gives up silently
	if len(*spoken) != 0 {
		t.Fatalf("a reminder past 30 minutes should give up, spoke %v", *spoken)
	}
	mu.Lock()
	left := len(pending())
	mu.Unlock()
	if left != 0 {
		t.Fatalf("the reminder should be finished after giving up, pending=%d", left)
	}
}
