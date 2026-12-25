package vars

import (
	"sync"
)

// Speech recognition health is tracked here so that a failure in one optional
// subsystem (voice) can be reported clearly instead of being mistaken for a
// total startup failure. The whole reason a missing whisper.cpp model used to
// present as "wire-pod is not setup" is that the STT error propagated all the
// way up and aborted server startup; with this record the pod can finish
// starting and then tell the user precisely what is — and isn't — working.
var (
	sttMu       sync.RWMutex
	sttReason   string
	sttDisabled bool
)

// SetSttUnavailable records why speech recognition could not be initialized.
// An empty reason clears any previous record (i.e. speech recovered).
func SetSttUnavailable(reason error) {
	sttMu.Lock()
	defer sttMu.Unlock()
	if reason == nil {
		sttReason = ""
		sttDisabled = false
		return
	}
	sttReason = reason.Error()
	sttDisabled = true
}

// SttUnavailable reports whether the speech backend failed to initialize, along
// with the concrete reason suitable for a log line or status page.
func SttUnavailable() (unavailable bool, reason string) {
	sttMu.RLock()
	defer sttMu.RUnlock()
	return sttDisabled, sttReason
}
