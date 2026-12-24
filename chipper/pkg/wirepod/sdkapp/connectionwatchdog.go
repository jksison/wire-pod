package sdkapp

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/fforchino/vector-go-sdk/pkg/vectorpb"
	"github.com/kercre123/wire-pod/chipper/pkg/botconn"
	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/mdnshandler"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

// The connection watchdog makes robot-link recovery proactive instead of
// purely reactive. Existing machinery heals connections when the robot's next
// /ok poll arrives (connCheck → MarkBotSeenByIP, jdocspinger re-dials, unknown
// IPs trigger _ankivector re-learning). If the robot is gone or the network
// path broke, nothing polls and the pod stays broken until the robot happens
// to reach out again. The watchdog closes that gap: when an activated robot's
// presence goes stale it actively probes, re-learns the robot's IP, and
// re-announces our mDNS record so Vector can find us again.
const (
	// How often the sweep runs.
	watchdogTickInterval = 30 * time.Second
	// No contact from a robot for longer than this counts as stale. Generously
	// above vars.BotActiveWindow (30s) so brief Wi-Fi blips don't false-positive.
	watchdogStaleAfter = 60 * time.Second
	// Timeout for the active probe RPC.
	watchdogProbeTimeout = 10 * time.Second
	// Cap on recovery retry backoff (successive failures wait 60s, 120s, 240s,
	// then cap at 5 minutes).
	watchdogMaxBackoff = 5 * time.Minute
)

// Test seams — override in tests to avoid real network calls.
var (
	watchdogProbeFn    = defaultWatchdogProbe
	watchdogRecoverFn  = defaultWatchdogRecover
	watchdogAnnounceFn = mdnshandler.PostmDNSNow
)

type robotWatchState struct {
	lost         bool
	failCount    int
	backoffUntil time.Time
	probing      bool
}

var (
	watchdogMu    sync.Mutex
	watchdogState = map[string]*robotWatchState{}
)

// InitConnectionWatchdog starts the proactive robot-link watchdog. Set
// CONNECTION_WATCHDOG_ENABLED=false to disable. With no activated robots it
// idles harmlessly (useful for Docker/headless deployments without a robot).
func InitConnectionWatchdog() {
	if os.Getenv("CONNECTION_WATCHDOG_ENABLED") == "false" {
		logger.Println("Connection watchdog disabled")
		return
	}
	go func() {
		ticker := time.NewTicker(watchdogTickInterval)
		defer ticker.Stop()
		for range ticker.C {
			watchdogSweep(time.Now())
		}
	}()
	logger.Println("Connection watchdog started (stale after " + watchdogStaleAfter.String() + ")")
}

// defaultWatchdogProbe mirrors the jdocs ping: dial through botconn (cached
// connection, re-dials when the robot's recorded info changed) and issue a
// cheap read-only RPC. gRPC's transport-level reconnect means a cached conn to
// a rebooted robot with the same IP often heals on its own here.
func defaultWatchdogProbe(esn string) error {
	v, err := botconn.Get(esn)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), watchdogProbeTimeout)
	defer cancel()
	_, err = v.Conn.PullJdocs(ctx, &vectorpb.PullJdocsRequest{
		JdocTypes: []vectorpb.JdocType{vectorpb.JdocType_ROBOT_SETTINGS},
	})
	return err
}

// defaultWatchdogRecover re-learns the robot's current IP by browsing
// _ankivector. RunMDNS calls vars.SetBotIP on a match, which updates the
// recorded address; botconn.Get then sees changed info and transparently
// re-dials the cached connection. The dedup key is unique per attempt so the
// watchdog's own retries are never blocked by RunMDNS's once-per-IP list;
// the sweep backoff bounds how often this runs. (Known minor cost: RunMDNS's
// mdnsAlreadyRun dedup slice grows one entry per failed recovery — bounded by
// the 5-minute backoff cap and cleared on process restart; revisit for fleets.)
func defaultWatchdogRecover(esn string) {
	RunMDNS(fmt.Sprintf("watchdog-%s-%d", esn, time.Now().UnixNano()))
}

func watchdogSweep(now time.Time) {
	for _, robot := range vars.GetBotInfo().Robots {
		go watchdogHandleRobot(robot, now)
	}
}

// watchdogHandleRobot evaluates one robot: fresh presence resets state; stale
// or never-seen presence triggers a probe, and probe failure escalates to
// LOST with recovery attempts and exponential backoff. Called concurrently
// from the sweep (one goroutine per robot) and directly in tests.
func watchdogHandleRobot(robot vars.BotInfoRobot, now time.Time) {
	if !robot.Activated {
		return
	}

	watchdogMu.Lock()
	st, ok := watchdogState[robot.Esn]
	if !ok {
		st = &robotWatchState{}
		watchdogState[robot.Esn] = st
	}
	if st.probing || now.Before(st.backoffUntil) {
		watchdogMu.Unlock()
		return
	}
	st.probing = true
	watchdogMu.Unlock()

	defer func() {
		watchdogMu.Lock()
		if s, exists := watchdogState[robot.Esn]; exists {
			s.probing = false
		}
		watchdogMu.Unlock()
	}()

	if lastSeen, seen := vars.BotLastSeen(robot.Esn); seen && now.Sub(lastSeen) <= watchdogStaleAfter {
		watchdogMu.Lock()
		wasLost := st.lost
		st.lost = false
		st.failCount = 0
		st.backoffUntil = time.Time{}
		watchdogMu.Unlock()
		if wasLost {
			logger.Println("Connection watchdog: robot " + robot.Esn + " RECOVERED")
		}
		return
	}

	err := watchdogProbeFn(robot.Esn)

	watchdogMu.Lock()
	st = watchdogState[robot.Esn] // sweep created it; be defensive anyway
	if st == nil {
		st = &robotWatchState{}
		watchdogState[robot.Esn] = st
	}
	wasLost := st.lost
	if err == nil {
		st.lost = false
		st.failCount = 0
		st.backoffUntil = time.Time{}
		watchdogMu.Unlock()
		// Refresh presence so the web UI's active-bots view and the next sweep
		// agree that this robot is reachable.
		vars.MarkBotSeen(robot.Esn)
		if wasLost {
			logger.Println("Connection watchdog: robot " + robot.Esn + " RECOVERED (probe)")
		}
		return
	}

	st.failCount++
	delay := watchdogTickInterval * time.Duration(1<<min(st.failCount, 4))
	if delay > watchdogMaxBackoff {
		delay = watchdogMaxBackoff
	}
	st.backoffUntil = now.Add(delay)
	st.lost = true
	watchdogMu.Unlock()

	if !wasLost {
		logger.Println("Connection watchdog: robot " + robot.Esn + " LOST (probe failed: " + err.Error() + ")")
	}
	watchdogRecoverFn(robot.Esn)
	watchdogAnnounceFn()
}
