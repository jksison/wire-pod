package assistant

import (
	"strings"
	"testing"
)

func TestChitchatResponseMatches(t *testing.T) {
	phrases := []string{
		"how are you",
		"how are you doing",
		"how are you doing today",
		"how's it going",
		"hows it going",
		"what's up",
		"whats up",
		"how do you do",
	}
	for _, p := range phrases {
		resp, ok := chitchatResponse(p)
		if !ok {
			t.Errorf("chitchatResponse(%q) not matched", p)
			continue
		}
		if len(strings.TrimSpace(resp)) == 0 {
			t.Errorf("chitchatResponse(%q) returned empty response", p)
		}
	}
}

func TestChitchatResponseNoFalsePositives(t *testing.T) {
	other := []string{
		"",
		"set a timer for 10 minutes",
		"how are you feeling about the weather tomorrow in toronto",
		"what time is it",
	}
	for _, p := range other {
		if _, ok := chitchatResponse(p); ok {
			t.Errorf("chitchatResponse(%q) should not match", p)
		}
	}
}
