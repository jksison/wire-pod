package speechrequest

import "github.com/kercre123/wire-pod/chipper/pkg/vars"

const (
	// defaultPauseToleranceMs is the historical end-of-speech silence window.
	defaultPauseToleranceMs = 500
	// minActiveFramesBeforeEnd (~180ms of speech) guards against coughs,
	// clicks, and noise blips ending a stream.
	minActiveFramesBeforeEnd = 18
	// frameMs is the VAD frame size: 320 bytes of 16kHz 16-bit mono PCM.
	frameMs = 10
)

// toleranceFrames converts a configured pause tolerance (ms) into VAD frames,
// falling back to the default for unset/invalid values.
func toleranceFrames(toleranceMs int) int {
	if toleranceMs <= 0 {
		toleranceMs = defaultPauseToleranceMs
	}
	return toleranceMs / frameMs
}

// speechEnded decides whether the utterance is over, given running VAD frame
// counts. Long commands contain natural breath pauses; a configurable
// tolerance (STT_PAUSE_TOLERANCE_MS) keeps the stream open through them so
// the tail isn't lost. The firmware's ~6s streaming cap bounds the worst case.
func speechEnded(activeFrames, inactiveFrames, toleranceMs int) bool {
	if activeFrames <= minActiveFramesBeforeEnd {
		return false
	}
	return inactiveFrames >= toleranceFrames(toleranceMs)
}

// configuredPauseToleranceMs reads the pause tolerance from config/env.
func configuredPauseToleranceMs() int {
	return vars.Config().STT.PauseToleranceMs
}
