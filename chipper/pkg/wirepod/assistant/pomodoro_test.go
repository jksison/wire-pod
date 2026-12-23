package assistant

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

// resetPomo isolates the package-level pomodoro state and points the data
// file at a temp dir for one test.
func resetPomo(t *testing.T) {
	t.Helper()
	origPath := vars.PomodoroPath
	vars.PomodoroPath = filepath.Join(t.TempDir(), "pomodoro.json")
	t.Cleanup(func() { vars.PomodoroPath = origPath })
	pomoMu.Lock()
	if pomoTimer != nil {
		pomoTimer.Stop()
	}
	pomoTimer, pomoState, pomoLoaded = nil, pomodoroState{}, false
	pomoMu.Unlock()
}

func TestParsePomodoroCommand(t *testing.T) {
	start := []string{
		"pomodoro start", "start pomodoro", "start a pomodoro", "start the pomodoro",
		"begin pomodoro", "pomodoro continue", "continue pomodoro", "resume pomodoro",
	}
	pause := []string{
		"pomodoro stop", "stop pomodoro", "pomodoro pause", "pause pomodoro",
		"pomodoro end", "end pomodoro", "stop the pomodoro",
	}
	report := []string{
		"pomodoro report", "pomodoro count", "how many pomodoros today", "pomodoro",
	}
	for _, p := range start {
		if c, ok := parsePomodoroCommand(p); !ok || c != pomoStart {
			t.Errorf("parsePomodoroCommand(%q) = (%v, %v), want pomoStart", p, c, ok)
		}
	}
	for _, p := range pause {
		if c, ok := parsePomodoroCommand(p); !ok || c != pomoPause {
			t.Errorf("parsePomodoroCommand(%q) = (%v, %v), want pomoPause", p, c, ok)
		}
	}
	for _, p := range report {
		if c, ok := parsePomodoroCommand(p); !ok || c != pomoReport {
			t.Errorf("parsePomodoroCommand(%q) = (%v, %v), want pomoReport", p, c, ok)
		}
	}
	other := []string{"set a timer for 10 minutes", "what is a pomodoro", "stop", "", "pomodoro enthusiast"}
	for _, p := range other {
		if _, ok := parsePomodoroCommand(p); ok {
			t.Errorf("parsePomodoroCommand(%q) should not match", p)
		}
	}
}

func TestPomoCountHelpers(t *testing.T) {
	days := []pomodoroDay{{Date: "2026-12-22", Count: 3}}
	if got := pomoCountFor(days, "2026-12-22"); got != 3 {
		t.Errorf("pomoCountFor = %d, want 3", got)
	}
	if got := pomoCountFor(days, "2026-12-23"); got != 0 {
		t.Errorf("missing date should count 0, got %d", got)
	}
	// upsert existing day
	days = pomoAddCount(days, "2026-12-22", 1)
	if got := pomoCountFor(days, "2026-12-22"); got != 4 {
		t.Errorf("after upsert = %d, want 4", got)
	}
	// insert new day and prune to the two most recent
	days = pomoAddCount(days, "2026-12-23", 2)
	days = pomoAddCount(days, "2026-12-21", 9) // old day must be pruned
	if len(days) != 2 {
		t.Fatalf("expected 2 days kept, got %d: %v", len(days), days)
	}
	if got := pomoCountFor(days, "2026-12-21"); got != 0 {
		t.Errorf("pruned day should be gone, got %d", got)
	}
	if got := pomoCountFor(days, "2026-12-23"); got != 2 {
		t.Errorf("new day count = %d, want 2", got)
	}
}

func TestPomoElapsedRemaining(t *testing.T) {
	start := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)

	// running focus: 10 minutes in
	a := &pomodoroActive{Phase: "focus", StartedAt: start}
	if got := pomoElapsed(a, start.Add(10*time.Minute)); got != 10*time.Minute {
		t.Errorf("elapsed = %v, want 10m", got)
	}
	if got := pomoRemaining(a, start.Add(10*time.Minute)); got != 15*time.Minute {
		t.Errorf("remaining = %v, want 15m", got)
	}

	// paused: accumulated time counts, time while paused does not
	a.Paused = true
	a.Accumulated = float64((5 * time.Minute).Seconds())
	if got := pomoElapsed(a, start.Add(60*time.Minute)); got != 5*time.Minute {
		t.Errorf("paused elapsed = %v, want 5m", got)
	}
	if got := pomoRemaining(a, start.Add(60*time.Minute)); got != 20*time.Minute {
		t.Errorf("paused remaining = %v, want 20m", got)
	}

	// resumed: accumulated + time since resume
	a.Paused = false
	a.StartedAt = start.Add(50 * time.Minute)
	if got := pomoElapsed(a, start.Add(60*time.Minute)); got != 15*time.Minute {
		t.Errorf("resumed elapsed = %v, want 15m", got)
	}

	// remaining clamps at zero past the phase end
	b := &pomodoroActive{Phase: "break", StartedAt: start}
	if got := pomoRemaining(b, start.Add(time.Hour)); got != 0 {
		t.Errorf("overdue remaining = %v, want 0", got)
	}
	if got := pomoElapsed(nil, start); got != 0 || pomoRemaining(nil, start) != 0 {
		t.Error("nil active must be zero")
	}
}

func TestPomoMinStr(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{25 * time.Minute, "25 minutes"},
		{90 * time.Second, "2 minutes"}, // rounds to nearest
		{20 * time.Second, "1 minute"},  // floor clamps at 1
		{0, "1 minute"},                 // never says "0 minutes"
		{5 * time.Minute, "5 minutes"},
	}
	for _, c := range cases {
		if got := pomoMinStr(c.d); got != c.want {
			t.Errorf("pomoMinStr(%v) = %q, want %q", c.d, got, c.want)
		}
	}
}

func TestSettlePomo(t *testing.T) {
	resetPomo(t) // settling can save to disk; keep it in a temp dir
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

	// overdue focus: counted, replaced by a fresh break
	pomoState = pomodoroState{Active: &pomodoroActive{
		Phase: "focus", StartedAt: now.Add(-30 * time.Minute), FocusDate: "2026-12-23",
	}}
	settlePomo(now)
	if pomoState.Active == nil || pomoState.Active.Phase != "break" {
		t.Fatalf("expected fresh break after settling focus, got %+v", pomoState.Active)
	}
	if got := pomoCountFor(pomoState.Days, "2026-12-23"); got != 1 {
		t.Errorf("settled focus not counted: %d", got)
	}

	// fresh break is untouched by settling
	settlePomo(now.Add(time.Minute))
	if pomoState.Active == nil || pomoState.Active.Phase != "break" {
		t.Fatal("settling should not disturb a fresh break")
	}

	// overdue break: simply over
	pomoState.Active.StartedAt = now.Add(-time.Hour)
	settlePomo(now)
	if pomoState.Active != nil {
		t.Errorf("expected idle after settling break, got %+v", pomoState.Active)
	}

	// paused sessions are never settled
	pomoState.Active = &pomodoroActive{
		Phase: "focus", StartedAt: now.Add(-time.Hour), Paused: true, Accumulated: 3000,
	}
	settlePomo(now)
	if pomoState.Active == nil || !pomoState.Active.Paused {
		t.Error("paused session must not be settled")
	}
}

func TestPomodoroVoiceFlow(t *testing.T) {
	resetPomo(t)
	spoken := captureSpeak(t)
	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")

	// start
	if !HandleText("ESN", "pomodoro start") {
		t.Fatal("start not handled")
	}
	pomoMu.Lock()
	a := pomoState.Active
	pomoMu.Unlock()
	if a == nil || a.Phase != "focus" {
		t.Fatalf("expected active focus session, got %+v", a)
	}
	if !strings.Contains(strings.ToLower((*spoken)[len(*spoken)-1]), "started") {
		t.Errorf("unexpected start reply: %q", (*spoken)[len(*spoken)-1])
	}

	// report with nothing completed yet
	HandleText("ESN", "pomodoro report")
	last := (*spoken)[len(*spoken)-1]
	if !strings.Contains(last, "0 pomodoros today") || !strings.Contains(last, "0 yesterday") {
		t.Errorf("unexpected report: %q", last)
	}

	// pause keeps elapsed progress
	pomoMu.Lock()
	pomoState.Active.StartedAt = time.Now().Add(-10 * time.Minute)
	pomoMu.Unlock()
	HandleText("ESN", "pomodoro stop")
	pomoMu.Lock()
	a = pomoState.Active
	pomoMu.Unlock()
	if a == nil || !a.Paused {
		t.Fatalf("expected paused session, got %+v", a)
	}
	if a.Accumulated < 9*60 || a.Accumulated > 11*60 {
		t.Errorf("expected ~10min accumulated, got %v", a.Accumulated)
	}

	// resume
	HandleText("ESN", "pomodoro start")
	pomoMu.Lock()
	a = pomoState.Active
	pomoMu.Unlock()
	if a == nil || a.Paused {
		t.Fatal("expected resumed session")
	}

	// simulate the focus timer firing: count it and start the break
	pomoFire()
	pomoMu.Lock()
	a = pomoState.Active
	count := pomoCountFor(pomoState.Days, today)
	pomoMu.Unlock()
	if a == nil || a.Phase != "break" {
		t.Fatalf("expected break after focus completion, got %+v", a)
	}
	if count != 1 {
		t.Errorf("expected 1 pomodoro today, got %d", count)
	}
	last = (*spoken)[len(*spoken)-1]
	if !strings.Contains(last, "complete") || !strings.Contains(last, "break") {
		t.Errorf("unexpected completion message: %q", last)
	}

	// report reflects the completed pomodoro
	HandleText("ESN", "pomodoro count")
	last = (*spoken)[len(*spoken)-1]
	if !strings.Contains(last, "1 pomodoro today") {
		t.Errorf("unexpected report: %q", last)
	}

	// end of break returns to idle
	pomoFire()
	pomoMu.Lock()
	a = pomoState.Active
	pomoMu.Unlock()
	if a != nil {
		t.Fatalf("expected idle after break, got %+v", a)
	}

	// persistence round-trip: reload from disk
	pomoMu.Lock()
	pomoLoaded, pomoState = false, pomodoroState{}
	pomoMu.Unlock()
	HandleText("ESN", "pomodoro report")
	last = (*spoken)[len(*spoken)-1]
	if !strings.Contains(last, "1 pomodoro today") {
		t.Errorf("count lost across reload: %q", last)
	}

	// yesterday's count is reported, and the day rollover resets today
	pomoMu.Lock()
	pomoState.Days = []pomodoroDay{{Date: yesterday, Count: 7}, {Date: today, Count: 2}}
	pomoMu.Unlock()
	HandleText("ESN", "pomodoro report")
	last = (*spoken)[len(*spoken)-1]
	if !strings.Contains(last, "2 pomodoros today") || !strings.Contains(last, "7 yesterday") {
		t.Errorf("unexpected report: %q", last)
	}
}

func TestPomodoroMidnightCompletion(t *testing.T) {
	resetPomo(t)
	spoken := captureSpeak(t)

	// a session started yesterday whose focus block just completed counts
	// toward yesterday, and the announcement names the day speakably
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	pomoMu.Lock()
	pomoState.Active = &pomodoroActive{
		Phase: "focus", StartedAt: time.Now().Add(-25 * time.Minute),
		FocusDate: yesterday, ESN: "ESN",
	}
	pomoMu.Unlock()

	pomoFire()

	last := (*spoken)[len(*spoken)-1]
	if !strings.Contains(last, "Pomodoro complete") {
		t.Fatalf("unexpected completion message: %q", last)
	}
	if strings.Contains(last, "for on") || strings.Contains(last, yesterday) {
		t.Errorf("midnight date must be spoken naturally, got %q", last)
	}
	pomoMu.Lock()
	count := pomoCountFor(pomoState.Days, yesterday)
	pomoMu.Unlock()
	if count != 1 {
		t.Errorf("expected yesterday's count to be 1, got %d", count)
	}
}

func TestPomodoroStatusReplies(t *testing.T) {
	resetPomo(t)
	spoken := captureSpeak(t)

	// pause with nothing running reports the daily count instead
	HandleText("ESN", "pomodoro stop")
	last := (*spoken)[len(*spoken)-1]
	if !strings.Contains(last, "no pomodoro running") || !strings.Contains(last, "0 today") {
		t.Errorf("unexpected idle-pause reply: %q", last)
	}

	HandleText("ESN", "pomodoro start")
	// starting again while running reports remaining time, not a restart
	HandleText("ESN", "pomodoro start")
	last = (*spoken)[len(*spoken)-1]
	if !strings.Contains(last, "already running") {
		t.Errorf("unexpected already-running reply: %q", last)
	}

	HandleText("ESN", "pomodoro pause")
	// pausing again reports the paused state
	HandleText("ESN", "pomodoro stop")
	last = (*spoken)[len(*spoken)-1]
	if !strings.Contains(last, "already paused") {
		t.Errorf("unexpected already-paused reply: %q", last)
	}
}

func TestPomodoroPassesThroughUnrelatedText(t *testing.T) {
	resetPomo(t)
	captureSpeak(t)
	for _, phrase := range []string{
		"set a timer for 25 minutes", "what is a pomodoro", "turn on the timer",
		"pomodoro enthusiast biography", "",
	} {
		if HandleText("ESN", phrase) {
			t.Errorf("%q should pass through to other handlers", phrase)
		}
	}
}
