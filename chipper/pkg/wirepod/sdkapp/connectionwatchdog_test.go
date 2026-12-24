package sdkapp

import (
	"errors"
	"testing"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

// resetWatchdogSeams clears global watchdog state and restores the injectable
// probe/recover/announce functions afterwards. Call at the start of every
// watchdog test (same seam pattern as preqs/feedback_test.go).
func resetWatchdogSeams(t *testing.T) {
	t.Helper()
	origProbe, origRecover, origAnnounce := watchdogProbeFn, watchdogRecoverFn, watchdogAnnounceFn
	watchdogMu.Lock()
	watchdogState = map[string]*robotWatchState{}
	watchdogMu.Unlock()
	t.Cleanup(func() {
		watchdogProbeFn, watchdogRecoverFn, watchdogAnnounceFn = origProbe, origRecover, origAnnounce
		watchdogMu.Lock()
		watchdogState = map[string]*robotWatchState{}
		watchdogMu.Unlock()
	})
}

// seedRobot registers an activated robot in the global bot store. RecordBot
// also tries to persist to disk, which may fail in test environments; the
// in-memory store is what GetBotInfo reads, which is all these tests need.
// Each test uses a unique 8-hex-digit ESN (vars.ValidESN format) so the
// global presence/bot stores don't interfere across tests.
func seedRobot(t *testing.T, esn string) vars.BotInfoRobot {
	t.Helper()
	_ = vars.RecordBot(esn, "10.0.0.55", "test-guid-"+esn)
	for _, robot := range vars.GetBotInfo().Robots {
		if robot.Esn == esn {
			return robot
		}
	}
	t.Fatalf("robot %s not found after RecordBot", esn)
	return vars.BotInfoRobot{}
}

func TestWatchdogFreshRobotNotProbed(t *testing.T) {
	resetWatchdogSeams(t)
	robot := seedRobot(t, "deadbeef")
	vars.MarkBotSeen(robot.Esn)

	probes := 0
	watchdogProbeFn = func(string) error {
		probes++
		return errors.New("must not probe a fresh robot")
	}

	watchdogHandleRobot(robot, time.Now())

	if probes != 0 {
		t.Fatalf("probe called %d times for a fresh robot", probes)
	}
	watchdogMu.Lock()
	st := watchdogState[robot.Esn]
	watchdogMu.Unlock()
	if st == nil || st.lost {
		t.Fatal("fresh robot should not be marked lost")
	}
}

func TestWatchdogStaleRobotProbeSuccessMarksSeen(t *testing.T) {
	resetWatchdogSeams(t)
	robot := seedRobot(t, "cafe1234") // never marked seen → stale/never-seen

	watchdogProbeFn = func(string) error { return nil }
	recovered, announced := 0, 0
	watchdogRecoverFn = func(string) { recovered++ }
	watchdogAnnounceFn = func() { announced++ }

	watchdogHandleRobot(robot, time.Now())

	if _, ok := vars.BotLastSeen(robot.Esn); !ok {
		t.Fatal("probe success should mark the robot seen")
	}
	if recovered != 0 || announced != 0 {
		t.Fatalf("unexpected recovery side effects: recover=%d announce=%d", recovered, announced)
	}
	watchdogMu.Lock()
	st := watchdogState[robot.Esn]
	watchdogMu.Unlock()
	if st.lost {
		t.Fatal("successful probe should not mark the robot lost")
	}
}

func TestWatchdogProbeFailureMarksLostAndBacksOff(t *testing.T) {
	resetWatchdogSeams(t)
	robot := seedRobot(t, "aaaa1111")

	watchdogProbeFn = func(string) error { return errors.New("dial tcp: connection refused") }
	recovered, announced := 0, 0
	watchdogRecoverFn = func(string) { recovered++ }
	watchdogAnnounceFn = func() { announced++ }

	now := time.Now()
	watchdogHandleRobot(robot, now)

	if recovered != 1 || announced != 1 {
		t.Fatalf("expected one recovery+announce, got recover=%d announce=%d", recovered, announced)
	}
	watchdogMu.Lock()
	st := watchdogState[robot.Esn]
	watchdogMu.Unlock()
	if !st.lost {
		t.Fatal("failed probe should mark the robot lost")
	}
	if !st.backoffUntil.After(now) {
		t.Fatal("failed probe should set a backoff deadline")
	}

	// An immediate re-check within the backoff window must be skipped so a
	// dead robot can't cause a dial storm.
	watchdogHandleRobot(robot, now.Add(time.Second))
	if recovered != 1 || announced != 1 {
		t.Fatal("backoff should suppress repeat recovery attempts")
	}
}

func TestWatchdogRecoversAfterBackoffExpires(t *testing.T) {
	resetWatchdogSeams(t)
	robot := seedRobot(t, "bbbb2222")

	watchdogProbeFn = func(string) error { return errors.New("no route to host") }
	watchdogRecoverFn = func(string) {}
	watchdogAnnounceFn = func() {}

	now := time.Now()
	watchdogHandleRobot(robot, now)

	// Backoff expires and the robot is reachable again.
	watchdogMu.Lock()
	watchdogState[robot.Esn].backoffUntil = time.Time{}
	watchdogMu.Unlock()
	watchdogProbeFn = func(string) error { return nil }

	watchdogHandleRobot(robot, now.Add(6*time.Minute))

	watchdogMu.Lock()
	st := watchdogState[robot.Esn]
	watchdogMu.Unlock()
	if st.lost || st.failCount != 0 || !st.backoffUntil.IsZero() {
		t.Fatalf("recovery should reset lost/failCount/backoff, got %+v", st)
	}
	if _, ok := vars.BotLastSeen(robot.Esn); !ok {
		t.Fatal("recovered robot should be marked seen")
	}
}

func TestWatchdogBackoffGrowsWithRepeatedFailures(t *testing.T) {
	resetWatchdogSeams(t)
	robot := seedRobot(t, "dddd4444")

	watchdogProbeFn = func(string) error { return errors.New("x") }
	watchdogRecoverFn = func(string) {}
	watchdogAnnounceFn = func() {}

	now := time.Now()
	watchdogHandleRobot(robot, now)
	watchdogMu.Lock()
	first := watchdogState[robot.Esn].backoffUntil.Sub(now)
	watchdogMu.Unlock()

	watchdogMu.Lock()
	watchdogState[robot.Esn].backoffUntil = time.Time{}
	watchdogMu.Unlock()
	watchdogHandleRobot(robot, now.Add(first))
	watchdogMu.Lock()
	second := watchdogState[robot.Esn].backoffUntil.Sub(now.Add(first))
	watchdogMu.Unlock()

	if !(second > first) {
		t.Fatalf("expected growing backoff, got %v then %v", first, second)
	}
}

func TestWatchdogSkipsNonActivatedRobot(t *testing.T) {
	resetWatchdogSeams(t)
	robot := vars.BotInfoRobot{Esn: "cccc3333", IPAddress: "10.0.0.56", Activated: false}

	probes := 0
	watchdogProbeFn = func(string) error {
		probes++
		return nil
	}

	watchdogHandleRobot(robot, time.Now())

	if probes != 0 {
		t.Fatal("non-activated robot should not be probed")
	}
}
