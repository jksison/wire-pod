package assistant

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

const maxFacts = 50

type memoryFact struct {
	Text    string `json:"text"`
	SavedAt string `json:"savedAt"`
}

var (
	memMu   sync.Mutex
	facts   []memoryFact
	memLoad bool
)

func memPath() string { return vars.MemoryPath }

func loadMem() {
	if memLoad {
		return
	}
	memLoad = true
	b, err := os.ReadFile(memPath())
	if err != nil {
		return
	}
	if err := json.Unmarshal(b, &facts); err != nil {
		logger.Println("Assistant: memory load error: " + err.Error())
	}
}

func saveMem() {
	b, _ := json.Marshal(facts)
	vars.WriteFileAtomic(memPath(), b, 0600)
}

func handleMemory(t, esn string) bool {
	switch {
	case t == "what do you remember" || t == "what do you know" || t == "list my memories":
		listMemories(esn)
		return true
	case t == "forget everything" || t == "clear your memory" || t == "forget all memories":
		memMu.Lock()
		loadMem()
		n := len(facts)
		facts = nil
		saveMem()
		memMu.Unlock()
		speak(esn, fmt.Sprintf("Done, I forgot %d things.", n))
		return true
	case strings.HasPrefix(t, "remember that ") || strings.HasPrefix(t, "remember this ") || strings.HasPrefix(t, "remember "):
		fact := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(t, "remember that "), "remember this "), "remember "))
		if fact == "" {
			speak(esn, "Remember what? Try: remember that my keys are in the drawer.")
			return true
		}
		addFact(fact)
		speak(esn, "Got it, I'll remember that.")
		return true
	}
	return false
}

func addFact(fact string) {
	memMu.Lock()
	defer memMu.Unlock()
	loadMem()
	facts = append(facts, memoryFact{Text: fact, SavedAt: time.Now().Format("2006-01-02")})
	if len(facts) > maxFacts {
		facts = facts[len(facts)-maxFacts:]
	}
	saveMem()
}

func listMemories(esn string) {
	memMu.Lock()
	loadMem()
	n := len(facts)
	var sample []string
	for _, f := range facts {
		if len(sample) < 5 {
			sample = append(sample, f.Text)
		}
	}
	memMu.Unlock()
	if n == 0 {
		speak(esn, "I don't remember anything yet. Try: remember that my keys are in the drawer.")
		return
	}
	speak(esn, fmt.Sprintf("I remember %d things. For example: %s.", n, strings.Join(sample, ". ")))
}

// MemoryFacts returns stored facts formatted for injection into the LLM system prompt.
func MemoryFacts() string {
	memMu.Lock()
	loadMem()
	var sb strings.Builder
	for _, f := range facts {
		sb.WriteString("- " + f.Text + "\n")
	}
	memMu.Unlock()
	return sb.String()
}
