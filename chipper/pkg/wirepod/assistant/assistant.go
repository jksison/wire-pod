// Package assistant handles extra voice commands beyond reminders:
// fun phrases, robot status, go-to-charger, a pomodoro timer, persistent
// memory for the LLM, a good-morning routine, and camera-based vision via
// the configured LLM.
package assistant

import (
	"strings"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
)

// Speak is assigned by the ttr package (to KGSim) to avoid an import cycle.
var Speak func(esn, text string) error

// WeatherFn is assigned by the ttr package to summarize weather for a location.
// units is the robot's preferred temperature unit ("F" or "C", possibly empty).
// Returns ("", "") on failure.
var WeatherFn func(location string, units string) (string, string)

func speak(esn, text string) {
	logger.Println("Assistant: speaking to " + esn + ": " + text)
	if Speak != nil {
		if err := Speak(esn, text); err != nil {
			logger.Println("Assistant: speak error: " + err.Error())
		}
	}
}

// HandleText routes assistant phrases. Returns true if handled.
func HandleText(esn, text string) bool {
	t := strings.ToLower(strings.TrimSpace(text))
	t = strings.TrimRight(t, ".!?")
	if t == "" {
		return false
	}

	switch {
	case handleAudioInterrupt(t, esn):
		return true
	case handleSpeechRate(t, esn):
		return true
	case handleVolume(t, esn):
		return true
	case handleTime(t, esn):
		return true
	case handlePomodoro(t, esn):
		return true
	case handleHoliday(t, esn):
		return true
	case handleChitchat(t, esn):
		return true
	case handleNews(t, esn):
		return true
	case handleFun(t, esn):
		return true
	case handleRobotStatus(t, esn):
		return true
	case handleMemory(t, esn):
		return true
	case t == "good morning":
		goodMorning(esn)
		return true
	case strings.Contains(t, "what do you see") || strings.Contains(t, "in front of you"):
		whatDoYouSee(esn)
		return true
	}
	return false
}
