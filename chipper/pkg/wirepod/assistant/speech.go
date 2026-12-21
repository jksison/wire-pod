package assistant

import (
	"fmt"

	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/speechrate"
)

// handleSpeechRate adjusts Vector's speaking speed on voice command.
// Faster = lower duration scalar; the speechrate package clamps and persists.
func handleSpeechRate(t, esn string) bool {
	switch t {
	case "speak faster", "talk faster", "speed up", "speak more quickly":
		before := speechrate.Get()
		after := speechrate.Nudge(-speechrate.Step)
		if after == before {
			speak(esn, "I'm already speaking as fast as I can.")
		} else {
			speak(esn, fmt.Sprintf("Speaking a bit faster, sir."))
		}
		return true
	case "speak slower", "talk slower", "slow down":
		before := speechrate.Get()
		after := speechrate.Nudge(speechrate.Step)
		if after == before {
			speak(esn, "I'm already speaking as slowly as I can.")
		} else {
			speak(esn, "Speaking a bit slower.")
		}
		return true
	case "speak normally", "normal speed", "reset speech speed", "normal speaking speed":
		speechrate.Reset()
		speak(esn, "Back to my normal speed.")
		return true
	}
	return false
}
