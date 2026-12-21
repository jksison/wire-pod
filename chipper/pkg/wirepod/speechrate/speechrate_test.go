package speechrate

import (
	"path/filepath"
	"testing"

	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

func TestSetClamps(t *testing.T) {
	vars.SpeechRatePath = filepath.Join(t.TempDir(), "speechRate.json")

	if got := Set(99); got != Max {
		t.Errorf("Set(99) = %v, want clamped to %v", got, Max)
	}
	if got := Set(-3); got != Min {
		t.Errorf("Set(-3) = %v, want clamped to %v", got, Min)
	}
	if got := Set(1.3); got != 1.3 {
		t.Errorf("Set(1.3) = %v, want 1.3", got)
	}
	if got := Get(); got != 1.3 {
		t.Errorf("Get() = %v, want 1.3", got)
	}
}

func TestNudgeMovesAndClamps(t *testing.T) {
	vars.SpeechRatePath = filepath.Join(t.TempDir(), "speechRate.json")
	Set(Default)

	before := Get()
	after := Nudge(-Step) // faster = shorter duration
	if after >= before {
		t.Errorf("Nudge(-Step) should lower the scalar: %v -> %v", before, after)
	}

	// hammer past the fast edge; must clamp, never go below Min
	for i := 0; i < 50; i++ {
		Nudge(-Step)
	}
	if got := Get(); got != Min {
		t.Errorf("expected clamp at Min=%v, got %v", Min, got)
	}
	for i := 0; i < 100; i++ {
		Nudge(Step)
	}
	if got := Get(); got != Max {
		t.Errorf("expected clamp at Max=%v, got %v", Max, got)
	}
}

func TestReset(t *testing.T) {
	vars.SpeechRatePath = filepath.Join(t.TempDir(), "speechRate.json")
	Set(0.6)
	if got := Reset(); got != Default {
		t.Errorf("Reset() = %v, want %v", got, Default)
	}
}

func TestPersistsAcrossReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "speechRate.json")
	vars.SpeechRatePath = path

	Set(1.45)

	// simulate a restart: fresh package state must re-read the file
	rate = 0
	loaded = false
	if got := Get(); got != 1.45 {
		t.Errorf("after reload Get() = %v, want persisted 1.45", got)
	}
}
