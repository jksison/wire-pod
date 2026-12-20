package reminders

import (
	"testing"
	"time"
)

func TestParseWhen(t *testing.T) {
	now := time.Date(2026, 12, 18, 15, 0, 0, 0, time.Local)
	tests := []struct {
		name string
		text string
		want time.Time
		ok   bool
	}{
		{"at 7 in afternoon rolls to tomorrow", "wake me up at 7", time.Date(2026, 12, 19, 7, 0, 0, 0, time.Local), true},
		{"at 8 when past rolls to tomorrow", "wake me up at 8", time.Date(2026, 12, 19, 8, 0, 0, 0, time.Local), true},
		{"at future hour today", "wake me up at 23", time.Date(2026, 12, 18, 23, 0, 0, 0, time.Local), true},
		{"at hh:mm", "remind me at 7:30", time.Date(2026, 12, 19, 7, 30, 0, 0, time.Local), true},
		{"in n minutes", "remind me in 20 minutes", now.Add(20 * time.Minute), true},
		{"in two minutes (whisper spells small numbers)", "wake me up in two minutes", now.Add(2 * time.Minute), true},
		{"in five minutes", "remind me in five minutes", now.Add(5 * time.Minute), true},
		{"in thirty minutes", "remind me in thirty minutes", now.Add(30 * time.Minute), true},
		{"in twenty one minutes", "remind me in twenty-one minutes", now.Add(21 * time.Minute), true},
		{"in 1 minute", "remind me in 1 minute", now.Add(time.Minute), true},
		{"in an hour", "remind me in an hour", now.Add(time.Hour), true},
		{"in n hours", "remind me in 3 hours", now.Add(3 * time.Hour), true},
		{"tomorrow at 9 with message", "remind me tomorrow at 9 to call mom", time.Date(2026, 12, 19, 9, 0, 0, 0, time.Local), true},
		{"tomorrow alone defaults 09:00", "wake me up tomorrow", time.Date(2026, 12, 19, 9, 0, 0, 0, time.Local), true},
		{"at 11pm", "wake me up at 11pm", time.Date(2026, 12, 18, 23, 0, 0, 0, time.Local), true},
		{"no time rejected", "remind me to do stuff", time.Time{}, false},
		{"garbage time rejected", "remind me atbanana", time.Time{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ParseWhen(tc.text, now)
			if ok != tc.ok {
				t.Fatalf("ParseWhen(%q) ok=%v, want %v", tc.text, ok, tc.ok)
			}
			if ok && !got.Equal(tc.want) {
				t.Fatalf("ParseWhen(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}

func TestExtractMessage(t *testing.T) {
	tests := []struct {
		text string
		want string
	}{
		{"remind me to take my meds at 7", "take my meds"},
		{"wake me up at 7", ""},
		{"wake me up in two minutes", ""},
		{"remind me in five minutes to stretch", "stretch"},
		{"remind me tomorrow at 9 to call mom", "call mom"},
		{"remind me in 20 minutes to stretch", "stretch"},
	}
	for _, tc := range tests {
		if got := ExtractMessage(tc.text); got != tc.want {
			t.Fatalf("ExtractMessage(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}
