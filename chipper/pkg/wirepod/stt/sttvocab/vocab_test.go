package sttvocab

import (
	"strings"
	"testing"
)

// The initial prompt biases whisper toward wire-pod's domain vocabulary so
// custom-feature words ("timer", "reminder", ...) survive transcription.

func TestBiasPromptContainsCoreTerms(t *testing.T) {
	p := BiasPrompt(nil)
	for _, term := range []string{"timer", "reminder", "alarm", "good morning", "wake me"} {
		if !strings.Contains(p, term) {
			t.Errorf("BiasPrompt missing core term %q: %q", term, p)
		}
	}
}

func TestBiasPromptIncludesExtrasDeduplicated(t *testing.T) {
	p := BiasPrompt([]string{"vector", "timer", "  wire pod  "})
	if strings.Count(p, "timer") != 1 {
		t.Errorf("expected 'timer' exactly once, got %q", p)
	}
	if !strings.Contains(p, "vector") {
		t.Errorf("missing extra term 'vector': %q", p)
	}
	if !strings.Contains(p, "wire pod") {
		t.Errorf("extra terms must be trimmed: %q", p)
	}
}

func TestBiasPromptRespectsLengthCap(t *testing.T) {
	extras := make([]string, 200)
	for i := range extras {
		extras[i] = "extraword"
	}
	p := BiasPrompt(extras)
	if len([]rune(p)) > MaxPromptRunes {
		t.Errorf("prompt %d runes exceeds cap %d", len([]rune(p)), MaxPromptRunes)
	}
	if p == "" {
		t.Error("prompt must never be empty")
	}
}

func TestBiasPromptIgnoresJunk(t *testing.T) {
	p := BiasPrompt([]string{"", "   ", ",", "\t"})
	if strings.Contains(p, ",,") || strings.Contains(p, " ,") {
		t.Errorf("junk terms must be dropped: %q", p)
	}
}

func TestParseExtraVocab(t *testing.T) {
	got := ParseExtraVocab("timer,  alarm ;; dice,,good morning")
	want := []string{"timer", "alarm", "dice", "good morning"}
	if len(got) != len(want) {
		t.Fatalf("ParseExtraVocab = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("term %d = %q, want %q", i, got[i], want[i])
		}
	}
	if ParseExtraVocab("") != nil && len(ParseExtraVocab("")) != 0 {
		t.Error("empty input must yield no terms")
	}
}
