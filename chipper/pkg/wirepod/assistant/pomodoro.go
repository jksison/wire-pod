package assistant

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

// Pomodoro timer: voice-controlled focus sessions of 25 minutes followed by
// a 5-minute break. "pomodoro start" begins (or resumes) a session,
// "pomodoro stop/pause/end" pauses it, and "pomodoro report" speaks the
// number of completed pomodoros for today plus yesterday's count.
//
// Only fully completed focus blocks count toward the daily total; pausing
// mid-focus keeps the elapsed progress so the session can be resumed.
// Completed counts are stored per date in a small file, so the totals reset
// on their own each day and yesterday's number survives until the day after.

const (
	pomoFocus = 25 * time.Minute
	pomoBreak = 5 * time.Minute
)

type pomodoroDay struct {
	Date  string `json:"date"` // "2006-01-02"
	Count int    `json:"count"`
}

type pomodoroActive struct {
	Phase       string    `json:"phase"`       // "focus" or "break"
	StartedAt   time.Time `json:"startedAt"`   // when the current phase (re)started
	Accumulated float64   `json:"accumulated"` // seconds elapsed in the phase before pauses
	Paused      bool      `json:"paused"`
	FocusDate   string    `json:"focusDate"` // day the focus pomodoro belongs to (midnight-safe)
	ESN         string    `json:"-"`         // robot to announce phase changes to (not persisted)
}

type pomodoroState struct {
	Days   []pomodoroDay   `json:"days"`
	Active *pomodoroActive `json:"active,omitempty"`
}

var (
	pomoMu     sync.Mutex
	pomoState  pomodoroState
	pomoLoaded bool
	pomoTimer  *time.Timer
)

func pomoPath() string { return vars.PomodoroPath }

func loadPomo() {
	if pomoLoaded {
		return
	}
	pomoLoaded = true
	b, err := os.ReadFile(pomoPath())
	if err != nil {
		return
	}
	if err := json.Unmarshal(b, &pomoState); err != nil {
		logger.Println("Assistant: pomodoro load error: " + err.Error())
		return
	}
	settlePomo(time.Now())
}

func savePomo() {
	// keep only the two most recent days: today and yesterday
	sort.Slice(pomoState.Days, func(i, j int) bool {
		return pomoState.Days[i].Date < pomoState.Days[j].Date
	})
	if len(pomoState.Days) > 2 {
		pomoState.Days = pomoState.Days[len(pomoState.Days)-2:]
	}
	b, _ := json.Marshal(pomoState)
	vars.WriteFileAtomic(pomoPath(), b, 0600)
}

// ---- pure helpers (tested directly) ----

// pomoCountFor returns the completed count recorded for a date (0 if none).
func pomoCountFor(days []pomodoroDay, date string) int {
	for _, d := range days {
		if d.Date == date {
			return d.Count
		}
	}
	return 0
}

// pomoAddCount upserts delta into the count for a date and returns the
// pruned slice (newest two dates only).
func pomoAddCount(days []pomodoroDay, date string, delta int) []pomodoroDay {
	found := false
	for i := range days {
		if days[i].Date == date {
			days[i].Count += delta
			found = true
			break
		}
	}
	if !found {
		days = append(days, pomodoroDay{Date: date, Count: delta})
	}
	sort.Slice(days, func(i, j int) bool { return days[i].Date < days[j].Date })
	if len(days) > 2 {
		days = days[len(days)-2:]
	}
	return days
}

// pomoPhaseDuration is the length of a focus or break phase.
func pomoPhaseDuration(phase string) time.Duration {
	if phase == "break" {
		return pomoBreak
	}
	return pomoFocus
}

// pomoElapsed returns how much of the current phase has been spent,
// including time before pauses but excluding time while paused.
func pomoElapsed(a *pomodoroActive, now time.Time) time.Duration {
	if a == nil {
		return 0
	}
	e := time.Duration(a.Accumulated * float64(time.Second))
	if !a.Paused {
		e += now.Sub(a.StartedAt)
	}
	if e < 0 {
		e = 0
	}
	return e
}

// pomoRemaining returns the time left in the current phase, clamped at zero.
func pomoRemaining(a *pomodoroActive, now time.Time) time.Duration {
	if a == nil {
		return 0
	}
	d := pomoPhaseDuration(a.Phase) - pomoElapsed(a, now)
	if d < 0 {
		return 0
	}
	return d
}

// pomoMinStr renders a duration as whole minutes rounded to nearest, e.g.
// "25 minutes", "1 minute". Used for elapsed/remaining announcements.
func pomoMinStr(d time.Duration) string {
	min := int((d + 30*time.Second) / time.Minute)
	if min < 1 {
		min = 1
	}
	if min == 1 {
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", min)
}

// pomoSettle resolves a phase whose time ran out while the pod was off:
// an overdue focus block is counted and replaced by a fresh break; an
// overdue break is simply over. Called on load, before any command runs.
func settlePomo(now time.Time) {
	a := pomoState.Active
	if a == nil || a.Paused {
		return
	}
	if pomoRemaining(a, now) > 0 {
		return
	}
	if a.Phase == "focus" {
		pomoState.Days = pomoAddCount(pomoState.Days, a.FocusDate, 1)
		pomoState.Active = &pomodoroActive{
			Phase:     "break",
			StartedAt: now,
			FocusDate: a.FocusDate,
		}
	} else {
		pomoState.Active = nil
	}
	savePomo()
}

// ---- command parsing ----

type pomoCommand int

const (
	pomoNone pomoCommand = iota
	pomoStart
	pomoPause
	pomoReport
)

// pomodoroCommands matches whole phrases only (transcriptions are short),
// same approach as the volume commands.
var pomodoroCommands = map[string]pomoCommand{
	// start / continue / resume
	"pomodoro start":           pomoStart,
	"start pomodoro":           pomoStart,
	"start a pomodoro":         pomoStart,
	"start the pomodoro":       pomoStart,
	"start my pomodoro":        pomoStart,
	"begin pomodoro":           pomoStart,
	"begin a pomodoro":         pomoStart,
	"pomodoro timer start":     pomoStart,
	"start pomodoro timer":     pomoStart,
	"start the pomodoro timer": pomoStart,
	"pomodoro continue":        pomoStart,
	"continue pomodoro":        pomoStart,
	"continue the pomodoro":    pomoStart,
	"continue my pomodoro":     pomoStart,
	"resume pomodoro":          pomoStart,
	"pomodoro resume":          pomoStart,
	"resume the pomodoro":      pomoStart,
	// pause / stop / end
	"pomodoro stop":           pomoPause,
	"stop pomodoro":           pomoPause,
	"stop the pomodoro":       pomoPause,
	"stop my pomodoro":        pomoPause,
	"pomodoro pause":          pomoPause,
	"pause pomodoro":          pomoPause,
	"pause the pomodoro":      pomoPause,
	"pomodoro end":            pomoPause,
	"end pomodoro":            pomoPause,
	"end the pomodoro":        pomoPause,
	"end my pomodoro":         pomoPause,
	"stop the pomodoro timer": pomoPause,
	"end the pomodoro timer":  pomoPause,
	// report / status
	"pomodoro report":          pomoReport,
	"report pomodoro":          pomoReport,
	"pomodoro count":           pomoReport,
	"pomodoro stats":           pomoReport,
	"pomodoro status":          pomoReport,
	"pomodoros today":          pomoReport,
	"how many pomodoros":       pomoReport,
	"how many pomodoros today": pomoReport,
	"pomodoro":                 pomoReport,
}

// parsePomodoroCommand returns the command a phrase asks for. Pure — tested
// directly.
func parsePomodoroCommand(t string) (pomoCommand, bool) {
	c, found := pomodoroCommands[t]
	return c, found
}

// ---- handlers ----

// pomoArm schedules (or reschedules) the phase-completion timer. The caller
// must hold pomoMu. Stale timers are stopped first; a nil-or-zero delay is
// ignored because the phase is already over and will be settled on next use.
func pomoArm() {
	if pomoTimer != nil {
		pomoTimer.Stop()
		pomoTimer = nil
	}
	a := pomoState.Active
	if a == nil || a.Paused {
		return
	}
	d := pomoRemaining(a, time.Now())
	if d <= 0 {
		return
	}
	pomoTimer = time.AfterFunc(d, pomoFire)
}

// pomoFire runs when a phase's time is up: the focus block is counted and
// the break starts automatically; the end of the break returns to idle.
func pomoFire() {
	pomoMu.Lock()
	if pomoState.Active == nil {
		pomoMu.Unlock()
		return
	}
	a := pomoState.Active
	esn := a.ESN
	msg := ""
	now := time.Now()
	if a.Phase == "focus" {
		pomoState.Days = pomoAddCount(pomoState.Days, a.FocusDate, 1)
		count := pomoCountFor(pomoState.Days, a.FocusDate)
		today := now.Format("2006-01-02")
		when := "today"
		if a.FocusDate != today {
			// session started before midnight: name the day speakably
			// ("for December 22"), never the raw ISO date
			if d, err := time.Parse("2006-01-02", a.FocusDate); err == nil {
				when = fmt.Sprintf("%s %d", enMonths[d.Month()-1], d.Day())
			} else {
				when = "that day"
			}
		}
		pomoState.Active = &pomodoroActive{
			Phase:     "break",
			StartedAt: now,
			FocusDate: a.FocusDate,
			ESN:       esn,
		}
		savePomo()
		pomoArm()
		msg = fmt.Sprintf("Pomodoro complete. That's %d for %s. Time for a five minute break.", count, when)
	} else {
		pomoState.Active = nil
		savePomo()
		msg = "Your break is over. Say pomodoro start when you're ready for the next one."
	}
	pomoMu.Unlock()
	logger.Println("Assistant: pomodoro: " + msg)
	speak(esn, msg)
}

func handlePomodoro(t, esn string) bool {
	cmd, ok := parsePomodoroCommand(t)
	if !ok {
		return false
	}
	switch cmd {
	case pomoStart:
		pomodoroStart(esn)
	case pomoPause:
		pomodoroPause(esn)
	case pomoReport:
		pomodoroReport(esn)
	}
	return true
}

func pomodoroStart(esn string) {
	pomoMu.Lock()
	loadPomo()
	now := time.Now()
	if pomoState.Active == nil {
		pomoState.Active = &pomodoroActive{
			Phase:     "focus",
			StartedAt: now,
			FocusDate: now.Format("2006-01-02"),
			ESN:       esn,
		}
		savePomo()
		pomoArm()
		pomoMu.Unlock()
		speak(esn, "Pomodoro started. Twenty five minutes of focus — I'll tell you when the break is due.")
		return
	}
	a := pomoState.Active
	phase := a.Phase
	if a.Paused {
		a.Paused = false
		a.StartedAt = now
		a.ESN = esn
		savePomo()
		pomoArm()
		left := pomoRemaining(a, time.Now())
		pomoMu.Unlock()
		if phase == "break" {
			speak(esn, "Break resumed. "+pomoMinStr(left)+" left.")
		} else {
			speak(esn, "Pomodoro resumed. "+pomoMinStr(left)+" of focus left.")
		}
		return
	}
	left := pomoRemaining(a, now)
	pomoMu.Unlock()
	if phase == "break" {
		speak(esn, "You're already on a break. "+pomoMinStr(left)+" left.")
	} else {
		speak(esn, "Your pomodoro is already running. "+pomoMinStr(left)+" of focus left.")
	}
}

func pomodoroPause(esn string) {
	pomoMu.Lock()
	loadPomo()
	now := time.Now()
	if pomoState.Active == nil {
		count := pomoCountFor(pomoState.Days, now.Format("2006-01-02"))
		pomoMu.Unlock()
		speak(esn, fmt.Sprintf("There's no pomodoro running. You've completed %d today.", count))
		return
	}
	a := pomoState.Active
	if a.Paused {
		left := pomoRemaining(a, now)
		pomoMu.Unlock()
		speak(esn, "The pomodoro is already paused, "+pomoMinStr(left)+" left. Say pomodoro start to continue.")
		return
	}
	a.Accumulated += float64(pomoElapsed(a, now).Seconds())
	a.Paused = true
	savePomo()
	if pomoTimer != nil {
		pomoTimer.Stop()
		pomoTimer = nil
	}
	left := pomoRemaining(a, now)
	phase := a.Phase
	pomoMu.Unlock()
	if phase == "break" {
		speak(esn, "Break paused with "+pomoMinStr(left)+" left.")
	} else {
		speak(esn, "Pomodoro paused with "+pomoMinStr(left)+" of focus left. Say pomodoro start to continue.")
	}
}

func pomodoroReport(esn string) {
	pomoMu.Lock()
	loadPomo()
	now := time.Now()
	today := now.Format("2006-01-02")
	yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
	todayCount := pomoCountFor(pomoState.Days, today)
	yestCount := pomoCountFor(pomoState.Days, yesterday)
	var sb strings.Builder
	if todayCount == 1 {
		sb.WriteString("You've completed 1 pomodoro today")
	} else {
		sb.WriteString(fmt.Sprintf("You've completed %d pomodoros today", todayCount))
	}
	if yestCount == 1 {
		sb.WriteString(", and 1 yesterday.")
	} else {
		sb.WriteString(fmt.Sprintf(", and %d yesterday.", yestCount))
	}
	if a := pomoState.Active; a != nil {
		left := pomoRemaining(a, now)
		switch {
		case a.Phase == "break":
			if a.Paused {
				sb.WriteString(" Your break is paused, " + pomoMinStr(left) + " left.")
			} else {
				sb.WriteString(" You're on a break, " + pomoMinStr(left) + " left.")
			}
		case a.Paused:
			sb.WriteString(" Your current pomodoro is paused, " + pomoMinStr(left) + " of focus left.")
		default:
			sb.WriteString(" Your current pomodoro has " + pomoMinStr(left) + " of focus left.")
		}
	}
	msg := sb.String()
	pomoMu.Unlock()
	speak(esn, msg)
}
