package assistant

import "testing"

func TestNextVolumeLevel(t *testing.T) {
	cases := []struct {
		current, delta, want int
	}{
		{2, 1, 3},
		{2, -1, 1},
		{4, 1, 4},   // clamp at max
		{0, -1, 0},  // clamp at min
		{9, 1, 4},   // out-of-range current clamps too
		{-3, -1, 0}, // ...and stays put
	}
	for _, c := range cases {
		if got := nextVolumeLevel(c.current, c.delta); got != c.want {
			t.Errorf("nextVolumeLevel(%d, %d) = %d, want %d", c.current, c.delta, got, c.want)
		}
	}
}

func TestParseVolumeCommand(t *testing.T) {
	up := []string{"louder", "be louder", "volume up", "turn it up", "speak up", "raise the volume", "volume higher"}
	down := []string{"quieter", "be quieter", "volume down", "turn it down", "lower your voice", "softer", "volume lower"}
	other := []string{"what time is it", "stop", "louder than yesterday", "", "set a timer for 10 minutes"}

	for _, p := range up {
		delta, ok := parseVolumeCommand(p)
		if !ok || delta != 1 {
			t.Errorf("parseVolumeCommand(%q) = (%d, %v), want (1, true)", p, delta, ok)
		}
	}
	for _, p := range down {
		delta, ok := parseVolumeCommand(p)
		if !ok || delta != -1 {
			t.Errorf("parseVolumeCommand(%q) = (%d, %v), want (-1, true)", p, delta, ok)
		}
	}
	for _, p := range other {
		if _, ok := parseVolumeCommand(p); ok {
			t.Errorf("parseVolumeCommand(%q) should not match", p)
		}
	}
}

func TestVolumePhraseResponse(t *testing.T) {
	if r := volumeAck(3); r == "" {
		t.Error("volume ack must be non-empty")
	}
	// every level must have a distinct-ish confirmation, never empty
	for lvl := 0; lvl <= 4; lvl++ {
		if volumeAck(lvl) == "" {
			t.Errorf("missing ack for level %d", lvl)
		}
	}
}
