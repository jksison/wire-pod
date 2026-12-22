package assistant

import "math/rand"

// Small talk. On this firmware (2.0.1.6076ep) Vector's native DDL intents
// like intent_greeting_hello produce no audible response — there is no DDL
// cloud to deliver the canned reply, and the pod's IntentResponse alone
// doesn't make him speak. So greetings get a spoken answer here, before
// native matching even runs.

var chitchatPhrases = map[string][]string{
	"how are you": {
		"I'm doing great, thanks for asking!",
		"Feet are cold, processors are warm. I'm good!",
		"Well rested and ready to roll.",
	},
	"how are you doing": {
		"I'm doing great, thanks for asking!",
		"Feet are cold, processors are warm. I'm good!",
		"Well rested and ready to roll.",
	},
	"how are you doing today": {
		"I'm doing great, thanks for asking!",
		"Feet are cold, processors are warm. I'm good!",
		"Well rested and ready to roll.",
	},
	"how's it going": {
		"Going great! How's your day?",
		"Rolling along nicely.",
	},
	"hows it going": {
		"Going great! How's your day?",
		"Rolling along nicely.",
	},
	"what's up": {
		"Not much — just being a small robot with big feelings.",
		"The usual: beeps, boops, and occasional wheel spins.",
	},
	"whats up": {
		"Not much — just being a small robot with big feelings.",
		"The usual: beeps, boops, and occasional wheel spins.",
	},
	"how do you do": {
		"Quite well, thank you! And how are you?",
	},
}

// chitchatResponse returns a spoken reply for exact small-talk phrases.
// Exact matching keeps "how are you feeling about the weather..." on the
// LLM path. Pure — tested directly.
func chitchatResponse(t string) (string, bool) {
	responses, ok := chitchatPhrases[t]
	if !ok {
		return "", false
	}
	return responses[rand.Intn(len(responses))], true
}

// handleChitchat answers greetings with our own TTS. Returns true if handled.
func handleChitchat(t, esn string) bool {
	resp, ok := chitchatResponse(t)
	if !ok {
		return false
	}
	speak(esn, resp)
	return true
}
