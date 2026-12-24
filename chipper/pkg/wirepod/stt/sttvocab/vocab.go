// Package sttvocab builds the initial prompt used to bias speech
// transcription toward wire-pod's domain vocabulary. Whisper occasionally
// mangles words that are rare in its training data or specific to this
// setup ("pomodoro", "reminder"); seeding the decoder with a short list of
// expected terms measurably improves recognition of custom feature
// phrases. The list is kept deliberately small and factual — long prompts
// increase hallucination risk on silence.
package sttvocab

import "strings"

// MaxPromptRunes caps the built prompt so it can never grow into
// hallucination fuel.
const MaxPromptRunes = 200

// coreTerms are the wire-pod feature words worth biasing for on every
// transcription, regardless of user configuration.
//
// Order matters and is load-bearing: BiasPrompt emits terms in this order
// and stops at MaxPromptRunes, so a term added at the end can silently push
// an earlier one out of the prompt. Keep the words whisper most often
// mangles first — a multi-syllable or uncommon word ("pomodoro") is worth
// far more than a common one ("weather"), which the decoder finds on its own.
//
// Only add a term if some handler actually matches on it, and prefer the
// rarest keyword of a phrase over the whole phrase: biasing helps per-word,
// so "pomodoro" costs 9 runes while "pomodoro start" would cost 16.
var coreTerms = []string{
	// pomodoro timer (assistant/pomodoro.go) — the word whisper most often drops
	"pomodoro",
	// memory verses (memoryverse) — "verse" plus the category tags a user
	// is most likely to name; the other tags are common enough words
	"verse",
	"praise",
	"salvation",
	"courage",
	// reminders/alarms (reminders). There is no snooze command — the
	// recurring-alarms feature was deferred — so "snooze" is deliberately
	// absent: biasing for an unsupported phrase invites hallucinations.
	"reminder",
	"alarm",
	"wake me",
	// timers and general scheduling
	"timer",
	"cancel",
	// volume control (assistant/volume.go) — "louder"/"quieter" as one word
	"volume",
	"louder",
	"quieter",
	// good-morning routine (assistant/routine.go)
	"good morning",
	// holiday and date questions (assistant/holiday.go, time.go)
	"holiday",
	"Juneteenth",
	// weather (assistant/news.go via WeatherFn)
	"weather",
}

// ParseExtraVocab splits a user-supplied vocabulary string (comma or
// semicolon separated) into trimmed, non-empty terms.
func ParseExtraVocab(raw string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';'
	}) {
		if t := strings.TrimSpace(part); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// hasLetterOrDigit reports whether a term contains at least one letter or
// digit — punctuation-only junk is never worth biasing for.
func hasLetterOrDigit(s string) bool {
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return true
		}
	}
	return false
}

// BiasPrompt returns the whisper initial prompt: core vocabulary plus any
// extras, deduplicated and capped at MaxPromptRunes on a term boundary.
func BiasPrompt(extras []string) string {
	seen := map[string]bool{}
	var terms []string
	add := func(term string) {
		term = strings.TrimSpace(term)
		if term == "" || seen[term] || !hasLetterOrDigit(term) {
			return
		}
		seen[term] = true
		terms = append(terms, term)
	}
	for _, t := range coreTerms {
		add(t)
	}
	for _, t := range extras {
		add(t)
	}

	var b strings.Builder
	for _, t := range terms {
		candidate := b.String()
		if len([]rune(candidate))+len(t)+2 > MaxPromptRunes {
			break // stay under the cap; never emit a partial term
		}
		if b.Len() > 0 {
			b.WriteString(", ")
		}
		b.WriteString(t)
	}
	return b.String()
}
