package wirepod_ttr

import "testing"

// The continuous-conversation experiment: when keep-session-open is on,
// responses to voice commands are sent non-final so the firmware may keep
// (or re-open) the mic session. Normal mode must never change behaviour.
func TestIsFinalForResponse(t *testing.T) {
	if !isFinalForResponse(false) {
		t.Error("normal mode must send is_final=true")
	}
	if isFinalForResponse(true) {
		t.Error("keep-session-open mode must send is_final=false")
	}
}