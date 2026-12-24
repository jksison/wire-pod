// Package speechrate holds Vector's spoken-output speed: a duration scalar
// applied to SayText requests (below 1.0 speaks faster, above 1.0 slower).
// The value is persisted so it survives reboots.
package speechrate

import (
	"encoding/json"
	"os"
	"sync"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

const (
	Min     = 0.5
	Max     = 2.0
	Default = 1.3
	Step    = 0.15
)

var (
	mu     sync.Mutex
	rate   float32
	loaded bool
)

type storedRate struct {
	Rate float32 `json:"rate"`
}

func load() {
	if loaded {
		return
	}
	loaded = true
	rate = Default
	b, err := os.ReadFile(vars.SpeechRatePath)
	if err != nil {
		return
	}
	var s storedRate
	if err := json.Unmarshal(b, &s); err != nil {
		logger.Println("SpeechRate: load error: " + err.Error())
		return
	}
	rate = clamp(s.Rate)
}

func clamp(r float32) float32 {
	if r < Min {
		return Min
	}
	if r > Max {
		return Max
	}
	return r
}

// Get returns the current duration scalar, loading it from disk once.
func Get() float32 {
	mu.Lock()
	defer mu.Unlock()
	load()
	return rate
}

// Set clamps, applies, and persists a new scalar; returns the applied value.
func Set(r float32) float32 {
	mu.Lock()
	defer mu.Unlock()
	load()
	rate = clamp(r)
	b, _ := json.Marshal(storedRate{Rate: rate})
	vars.WriteFileAtomic(vars.SpeechRatePath, b, 0600)
	return rate
}

// Nudge adjusts the scalar by delta (negative = faster) and returns the
// applied value.
func Nudge(delta float32) float32 {
	return Set(Get() + delta)
}

// Reset returns speech to the default speed.
func Reset() float32 {
	return Set(Default)
}
