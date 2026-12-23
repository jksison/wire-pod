package assistant

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/speechrate"
)

// captureSpeak stubs the Speak hook and returns the slice of spoken text.
func captureSpeak(t *testing.T) *[]string {
	t.Helper()
	var got []string
	orig := Speak
	Speak = func(esn, text string) error {
		got = append(got, text)
		return nil
	}
	t.Cleanup(func() { Speak = orig })
	return &got
}

func TestHandlesFunPhrases(t *testing.T) {
	spoken := captureSpeak(t)
	for _, phrase := range []string{"flip a coin", "roll a d20", "roll a dice"} {
		if !HandleText("ESN", phrase) {
			t.Errorf("expected %q to be handled", phrase)
		}
	}
	if len(*spoken) != 3 {
		t.Errorf("expected 3 spoken responses, got %d", len(*spoken))
	}
}

func TestIgnoresUnrelatedText(t *testing.T) {
	captureSpeak(t)
	if HandleText("ESN", "what is the airspeed velocity of an unladen swallow") {
		t.Error("expected unrelated text to not be handled")
	}
	if HandleText("ESN", "") {
		t.Error("expected empty text to not be handled")
	}
}

func TestHandlesStatusAndVisionPhrases(t *testing.T) {
	captureSpeak(t)
	// these will fail to reach the robot, but must still be "handled"
	// (they speak an error line rather than falling through to the LLM)
	for _, phrase := range []string{"how's your battery", "go charge yourself", "what do you see", "whats in front of you"} {
		if !HandleText("ESN", phrase) {
			t.Errorf("expected %q to be handled", phrase)
		}
	}
}

func TestMemoryRoundTrip(t *testing.T) {
	spoken := captureSpeak(t)
	origPath := vars.MemoryPath
	vars.MemoryPath = filepath.Join(t.TempDir(), "assistantMemory.json")
	t.Cleanup(func() { vars.MemoryPath = origPath })
	// reset package-level memory state for this test
	memMu.Lock()
	facts, memLoad = nil, false
	memMu.Unlock()

	if !HandleText("ESN", "remember that the spare keys are in the drawer") {
		t.Fatal("expected remember phrase to be handled")
	}
	if got := MemoryFacts(); !strings.Contains(got, "spare keys") {
		t.Errorf("MemoryFacts missing stored fact: %q", got)
	}
	if !HandleText("ESN", "forget everything") {
		t.Fatal("expected forget phrase to be handled")
	}
	if got := MemoryFacts(); got != "" {
		t.Errorf("expected memory cleared, got %q", got)
	}
	if len(*spoken) != 2 {
		t.Errorf("expected 2 spoken responses, got %d: %v", len(*spoken), *spoken)
	}
}

func TestGoodMorningIsHandled(t *testing.T) {
	spoken := captureSpeak(t)
	WeatherFn = func(loc string, units string) (string, string) {
		return "It's cloudy and 4 degrees", "outside"
	}
	t.Cleanup(func() { WeatherFn = nil })
	if !HandleText("ESN", "good morning") {
		t.Fatal("expected good morning to be handled")
	}
	if len(*spoken) == 0 || !strings.Contains((*spoken)[0], "Good morning") {
		t.Errorf("unexpected spoken output: %v", *spoken)
	}
}

func TestStopPhrasePassesThroughWhenNoAudio(t *testing.T) {
	captureSpeak(t)
	// nothing is streaming, so "stop" must fall through to native intents
	for _, phrase := range []string{"stop", "stop playing", "stop the music"} {
		if HandleText("ESN", phrase) {
			t.Errorf("%q should pass through when no audio is playing", phrase)
		}
	}
}

func TestStopPhraseInterruptsActiveAudio(t *testing.T) {
	spoken := captureSpeak(t)
	origCancel := CancelAudioFn
	CancelAudioFn = func(esn string) bool { return true }
	t.Cleanup(func() { CancelAudioFn = origCancel })

	for _, phrase := range []string{"stop", "stop playing", "stop the audio", "interrupt"} {
		if !HandleText("ESN", phrase) {
			t.Errorf("%q should be handled while audio is playing", phrase)
		}
	}
	if len(*spoken) != 4 {
		t.Errorf("expected a confirmation per interrupt, got %v", *spoken)
	}
	for _, s := range *spoken {
		if !strings.Contains(strings.ToLower(s), "stop") {
			t.Errorf("unexpected confirmation: %q", s)
		}
	}
}

func TestSpeechRatePhrases(t *testing.T) {
	spoken := captureSpeak(t)
	vars.SpeechRatePath = filepath.Join(t.TempDir(), "speechRate.json")
	speechrate.Set(speechrate.Default)

	if !HandleText("ESN", "speak faster") {
		t.Fatal("speak faster not handled")
	}
	if got := speechrate.Get(); got >= speechrate.Default {
		t.Errorf("expected faster (lower scalar), got %v", got)
	}

	if !HandleText("ESN", "slow down") {
		t.Fatal("slow down not handled")
	}
	if got := speechrate.Get(); got <= speechrate.Default-speechrate.Step {
		t.Errorf("expected slower after slow down, got %v", got)
	}

	if !HandleText("ESN", "speak normally") {
		t.Fatal("speak normally not handled")
	}
	if got := speechrate.Get(); got != speechrate.Default {
		t.Errorf("expected reset to default, got %v", got)
	}

	// clamping: hammer the fast edge, then confirm the boundary message
	for i := 0; i < 50; i++ {
		HandleText("ESN", "speak faster")
	}
	if got := speechrate.Get(); got != speechrate.Min {
		t.Errorf("expected clamp at min, got %v", got)
	}
	*spoken = nil
	HandleText("ESN", "speak faster")
	if len(*spoken) == 0 || !strings.Contains(strings.ToLower((*spoken)[len(*spoken)-1]), "fast") {
		t.Errorf("expected boundary acknowledgement, got %v", *spoken)
	}

	// unrelated text passes through
	if HandleText("ESN", "speak of the devil") {
		t.Error("unrelated speech phrase should pass through")
	}
}
