package assistant

import (
	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/sdkapp"
)

// CancelAudioFn is the interrupt hook, overridable in tests. It cancels any
// audio stream playing on the bot and reports whether something was playing.
var CancelAudioFn = sdkapp.CancelAudio

// audioStopPhrases only intercept when audio is actually streaming; otherwise
// they fall through so native "stop" intents keep working.
var audioStopPhrases = map[string]bool{
	"stop":           true,
	"stop playing":   true,
	"stop the audio": true,
	"stop audio":     true,
	"stop the music": true,
	"stop music":     true,
	"stop the sound": true,
	"stop sound":     true,
	"interrupt":      true,
}

// handleAudioInterrupt stops streamed audio on the robot ("stop", "interrupt").
// Returns false when nothing is playing so the phrase reaches other handlers.
func handleAudioInterrupt(t, esn string) bool {
	if !audioStopPhrases[t] {
		return false
	}
	if !CancelAudioFn(esn) {
		return false
	}
	speak(esn, "Stopped.")
	return true
}
