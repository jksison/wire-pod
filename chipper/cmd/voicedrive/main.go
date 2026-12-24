// Command voicedrive exercises the assistant's phrase dispatch exactly as
// chipper does at runtime, without needing a connected robot. It prints the
// reply each phrase would produce so command coverage can be checked by eye
// or in CI.
//
// Run from the chipper/ directory:
//
//	go run ./cmd/voicedrive
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/assistant"
	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/memoryverse"
	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/reminders"
	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/stt/sttvocab"
)

// phrase lists the utterances a user might say. Each is run through the real
// HandleText chain in the same order chipper uses (reminders -> memoryverse ->
// assistant), so a phrase that no feature claims shows up as UNCLAIMED.
var phrases = []string{
	// pomodoro
	"pomodoro start", "start pomodoro", "resume pomodoro", "continue pomodoro",
	"pomodoro stop", "pause pomodoro", "end pomodoro", "pomodoro report",
	"pomodoro count", "how many pomodoros today", "pomodoro",
	// timers & alarms
	"set a timer for 10 minutes", "timer for 5 minutes",
	"wake me up at 7 am", "set an alarm for 6:30",
	"remind me to take my meds in 20 minutes",
	"what are my reminders", "cancel the reminder about the dentist",
	// volume
	"louder", "quieter", "volume up", "turn it down", "max volume",
	// speech rate
	"speak faster", "slow down", "speak normally",
	// memory & misc assistant
	"remember that the spare keys are in the drawer",
	"what do you remember", "forget everything",
	"how are you", "what's up", "good morning",
	"what do you see", "what is the weather in Boston",
	"when is thanksgiving", "what day is it",
	// memory verse — every documented phrasing shape, incl. each bias vocab tag
	"memory verse", "memory verse about hope", "give me a love memory verse",
	"read me a memory verse about praise",
	"memory verse about salvation", "memory verse about courage",
	"what memory verse did you read today?",
	"read the memory verses from yesterday", "read them",
	// things that must NOT be claimed by a feature (must fall through to LLM)
	"what is a pomodoro", "pomodoro enthusiast biography",
	"what is the weather in Boston", // intent/LLM path, not HandleText
	"when is thanksgiving",          // intent/LLM path, not HandleText
	"speak of the devil", "",
}

func main() {
	// Keep all feature state in a scratch dir so this never touches real data.
	// Every path defaults to a relative "./file.json", which resolves against
	// the process working directory (chipper/) — forgetting one of these writes
	// state into the repo tree instead of a temp dir.
	tmp, err := os.MkdirTemp("", "voicedrive")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)
	vars.MemoryPath = filepath.Join(tmp, "assistantMemory.json")
	vars.PomodoroPath = filepath.Join(tmp, "pomodoro.json")
	vars.VerseLibraryPath = filepath.Join(tmp, "verseLibrary.json")
	vars.VerseHistoryPath = filepath.Join(tmp, "verseHistory.json")

	said := ""
	capture := func(esn, text string) error { said = text; return nil }
	assistant.Speak = capture
	memoryverse.Speak = capture
	reminders.Speak = capture

	fmt.Println("=== whisper bias prompt ===")
	p := sttvocab.BiasPrompt(sttvocab.ParseExtraVocab(os.Getenv("STT_VOCAB")))
	fmt.Printf("%s\n[%d/%d runes]\n\n", p, len([]rune(p)), sttvocab.MaxPromptRunes)

	fmt.Println("=== phrase dispatch ===")
	for _, ph := range phrases {
		said = ""
		owner := "UNCLAIMED -> falls through to LLM"
		if reminders.HandleText("ESN", ph) {
			owner = "reminders"
		} else if memoryverse.HandleText("ESN", ph) {
			owner = "memoryverse"
		} else if assistant.HandleText("ESN", ph) {
			owner = "assistant"
		}
		reply := said
		if reply == "" {
			reply = "(no speech)"
		}
		if len([]rune(reply)) > 70 {
			reply = string([]rune(reply)[:67]) + "..."
		}
		fmt.Printf("%-46s | %-11s | %s\n", fmt.Sprintf("%q", ph), owner, strings.ReplaceAll(reply, "\n", " "))
	}
}
