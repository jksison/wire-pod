package assistant

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/fforchino/vector-go-sdk/pkg/vectorpb"
	"github.com/kercre123/wire-pod/chipper/pkg/botconn"
	"github.com/kercre123/wire-pod/chipper/pkg/logger"
)

// Voice volume control via the SetMasterVolume RPC (discrete levels 0-4:
// low, medium-low, medium, medium-high, high). The external interface has
// no getter, so we track our own notion of the current level; it starts at
// medium and resets if the pod restarts. Vector's physical volume button
// can also change the real level behind our back — the RPC is absolute,
// not relative, which is the price of no getter.

const (
	volumeMin = 0
	volumeMax = 4
)

var (
	volumeMu      sync.Mutex
	currentVolume = vectorpb.MasterVolumeLevel_VOLUME_MEDIUM
)

// nextVolumeLevel applies a +/-1 step with clamping; out-of-range current
// values are pulled back into range first. Pure — tested directly.
func nextVolumeLevel(current, delta int) int {
	if current < volumeMin {
		current = volumeMin
	}
	if current > volumeMax {
		current = volumeMax
	}
	next := current + delta
	if next < volumeMin {
		return volumeMin
	}
	if next > volumeMax {
		return volumeMax
	}
	return next
}

// volumeCommands matches whole phrases only (transcriptions are short);
// substring matching would catch "louder than yesterday".
var volumeCommands = map[string]int{
	"louder":            1,
	"be louder":         1,
	"volume up":         1,
	"turn it up":        1,
	"speak up":          1,
	"raise the volume":  1,
	"increase volume":   1,
	"volume higher":     1,
	"quieter":           -1,
	"be quieter":        -1,
	"softer":            -1,
	"volume down":       -1,
	"turn it down":      -1,
	"lower your voice":  -1,
	"lower the volume":  -1,
	"decrease volume":   -1,
	"volume lower":      -1,
	"maximum volume":    volumeMax,
	"max volume":        volumeMax,
	"volume at maximum": volumeMax,
}

// parseVolumeCommand returns the step (+1/-1) or absolute level (>=0) a
// phrase asks for. Pure — tested directly.
func parseVolumeCommand(t string) (delta int, ok bool) {
	d, found := volumeCommands[t]
	return d, found
}

// volumeAck returns a short confirmation spoken at the new volume, so the
// user hears the change immediately.
func volumeAck(level int) string {
	switch level {
	case volumeMin:
		return "Muted."
	case 1:
		return " quieter."
	case 2:
		return " at medium volume."
	case 3:
		return " louder."
	default:
		return " at full volume."
	}
}

// handleVolume adjusts master volume. Returns true if the phrase matched.
func handleVolume(t, esn string) bool {
	delta, ok := parseVolumeCommand(t)
	if !ok {
		return false
	}
	volumeMu.Lock()
	level := int(currentVolume)
	if delta >= 0 && delta <= 1 {
		level = nextVolumeLevel(level, delta)
	} else {
		level = delta // absolute level phrase (maximum volume)
	}
	currentVolume = vectorpb.MasterVolumeLevel(level)
	volumeMu.Unlock()

	robot, err := botconn.Get(esn)
	if err != nil {
		logger.Println("volume: bot lookup failed: " + err.Error())
		speak(esn, "I can't change my volume right now.")
		return true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := robot.Conn.SetMasterVolume(ctx, &vectorpb.MasterVolumeRequest{
		VolumeLevel: vectorpb.MasterVolumeLevel(level),
	}); err != nil {
		logger.Println("volume: SetMasterVolume failed: " + err.Error())
		speak(esn, "I couldn't change my volume.")
		return true
	}
	logger.Println("volume set to level " + strconv.Itoa(level))
	// The confirmation itself is spoken at the new volume — instant feedback.
	speak(esn, "Okay,"+volumeAck(level))
	return true
}
