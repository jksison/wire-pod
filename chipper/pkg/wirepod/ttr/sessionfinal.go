package wirepod_ttr

import "github.com/kercre123/wire-pod/chipper/pkg/vars"

// isFinalForResponse decides the IsFinal flag sent with responses to voice
// commands. Normal mode always sends true (the session ends after our
// reply).
//
// EXPERIMENT RESULT (2026-02, firmware 2.0.1.6076ep): the KEEP_SESSION_OPEN
// toggle below does NOT give continuous conversation. Tested live: the robot
// never re-opened the mic without a wake word, and — worse — non-final
// responses suppressed Vector's own reply entirely (intent matched, response
// sent, robot silent). The firmware appears to defer local response handling
// until it sees is_final=true. Do not enable; kept only as a documented
// negative result. See docs/voice-commands.md (Implementation notes).
func isFinalForResponse(keepSessionOpen bool) bool {
	return !keepSessionOpen
}

// isFinalNow is the config-aware wrapper used at response sites.
// Always returns true in practice unless the (broken) experiment toggle is on.
func isFinalNow() bool {
	return isFinalForResponse(vars.Config().STT.KeepSessionOpen)
}
