package speechrequest

import "testing"

// Frames are 10ms of 16kHz audio each.

func TestSpeechEndedRequiresToleranceSilence(t *testing.T) {
	// 900ms tolerance: a 500ms pause mid-command must NOT end speech
	if speechEnded(200, 50, 900) {
		t.Error("500ms of silence should not end a command with 900ms tolerance")
	}
	// but a full tolerance window must
	if !speechEnded(200, 90, 900) {
		t.Error("900ms of silence should end speech at 900ms tolerance")
	}
}

func TestSpeechEndedDefaultTolerance(t *testing.T) {
	// default 500ms keeps the historical behavior: 50 inactive frames end it
	if !speechEnded(100, 50, 0) {
		t.Error("zero tolerance should fall back to the 500ms default")
	}
	if speechEnded(100, 49, 0) {
		t.Error("490ms of silence should not end speech at default tolerance")
	}
}

func TestSpeechEndedRequiresMinimumSpeech(t *testing.T) {
	// noise blips shorter than ~180ms of "speech" never end a stream,
	// no matter how much silence followed (guards against coughs/clicks)
	if speechEnded(18, 500, 500) {
		t.Error("brief noise blips should not count as an utterance")
	}
	if !speechEnded(19, 500, 500) {
		t.Error("19 active frames of speech + long silence should end")
	}
}

func TestSpeechEndedToleranceFromConfig(t *testing.T) {
	// ms -> frames conversion used by the caller
	if got := toleranceFrames(750); got != 75 {
		t.Errorf("toleranceFrames(750) = %d, want 75", got)
	}
	if got := toleranceFrames(-5); got != 50 {
		t.Errorf("negative tolerance should fall back to default 50 frames, got %d", got)
	}
}
