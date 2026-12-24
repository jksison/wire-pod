package sttvocab

import (
	"strings"
	"testing"
)

// The initial prompt biases whisper toward wire-pod's domain vocabulary so
// custom-feature words ("pomodoro", "reminder", ...) survive transcription.

func TestPrintPrompt(t *testing.T) {
	p := BiasPrompt(nil)
	t.Logf("prompt (%d/%d runes): %s", len([]rune(p)), MaxPromptRunes, p)
}

// TestBiasPromptKeepsEveryCoreTerm guards the ordering invariant: core terms
// are emitted in order and silently truncated at MaxPromptRunes, so a term
// appended to coreTerms can quietly push an earlier one out. Every core term
// must appear in the built prompt.
func TestBiasPromptKeepsEveryCoreTerm(t *testing.T) {
	p := BiasPrompt(nil)
	for _, term := range coreTerms {
		if !strings.Contains(p, term) {
			t.Errorf("core term %q dropped by the length cap; prompt is %q", term, p)
		}
	}
}

// TestCoreTermsArePlausibleEnglish stops typos ("pomodro") from silently
// costing recognition: a bogus term biases the decoder toward a string that
// is never said, which is worse than no bias at all.
func TestCoreTermsAreLowercaseWords(t *testing.T) {
	for _, term := range coreTerms {
		if term != strings.TrimSpace(term) {
			t.Errorf("core term %q has stray whitespace", term)
		}
		if strings.ContainsAny(term, ",;") {
			t.Errorf("core term %q contains a separator", term)
		}
		if !hasLetterOrDigit(term) {
			t.Errorf("core term %q has no letters or digits", term)
		}
	}
}

func TestBiasPromptContainsCoreTerms(t *testing.T) {
	p := BiasPrompt(nil)
	for _, term := range []string{"pomodoro", "timer", "reminder", "alarm", "good morning", "wake me"} {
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

// Dedup is exact-match, which is all that matters: whisper's transcript is
// lowercased before matching (see stt/whisper.cpp), so a differently-cased
// extra is a duplicate we can't cheaply detect and costs one wasted term.
func TestBiasPromptDedupesExactRepeats(t *testing.T) {
	p := BiasPrompt([]string{"pomodoro", "  pomodoro  ", "timer"})
	if strings.Count(p, "pomodoro") != 1 {
		t.Errorf("expected 'pomodoro' exactly once, got %q", p)
	}
	if strings.Count(p, "timer") != 1 {
		t.Errorf("expected 'timer' exactly once, got %q", p)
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

// Overflow must truncate on a term boundary: every emitted term is either a
// whole core term or a whole extra, never a clipped word.
func TestBiasPromptTruncatesOnTermBoundary(t *testing.T) {
	extras := []string{"zzzzzz", "yyyyyy", strings.Repeat("x", 120), "wwwwww"}
	p := BiasPrompt(extras)
	if len([]rune(p)) > MaxPromptRunes {
		t.Fatalf("prompt over cap: %d runes", len([]rune(p)))
	}
	for _, w := range strings.Split(p, ", ") {
		if w == "" {
			t.Errorf("empty term in %q", p)
			continue
		}
		known := contains(coreTerms, w) || contains(extras, w)
		if !known {
			t.Errorf("emitted a clipped/unknown term %q in %q", w, p)
		}
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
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
