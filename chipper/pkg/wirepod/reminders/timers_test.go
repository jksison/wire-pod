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
	loaded, reminders, nextID, missedDone = false, nil, 0, false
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
