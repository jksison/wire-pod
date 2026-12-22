package wirepod_ttr

import "github.com/kercre123/wire-pod/chipper/pkg/vars"

// isFinalForResponse decides the IsFinal flag sent with responses to voice
// commands. Normal mode always sends true (the session ends after our
// reply). With keep-session-open enabled — the continuous-conversation
// experiment, gated by KEEP_SESSION_OPEN — replies go out non-final so the
// firmware may keep (or re-open) the mic session instead of closing it.
func isFinalForResponse(keepSessionOpen bool) bool {
	return !keepSessionOpen
}

// isFinalNow is the config-aware wrapper used at response sites.
func isFinalNow() bool {
	return isFinalForResponse(vars.Config().STT.KeepSessionOpen)
}
