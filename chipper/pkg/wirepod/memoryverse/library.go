package memoryverse

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
)

// Verse is one library entry. Text is KJV (public domain) — the seed ships
// with text, and additional or corrected wording arrives by validated corpus
// import; it is never generated, paraphrased, or substituted.
type Verse struct {
	ID        string   `json:"id"`
	Reference string   `json:"reference"`
	Text      string   `json:"text"`
	Tags      []string `json:"tags"`
}

// HasTag reports whether the verse carries the given category tag.
func (v Verse) HasTag(tag string) bool {
	for _, t := range v.Tags {
		if strings.EqualFold(t, tag) {
			return true
		}
	}
	return false
}

// Readable reports whether the verse can be selected for reading.
func (v Verse) Readable() bool { return strings.TrimSpace(v.Text) != "" }

var (
	mu        sync.Mutex // guards library + history; see select.go
	libLoaded bool
	library   []Verse
)

//go:embed seed/verses.seed.json
var seedJSON []byte

func libraryPath() string {
	if p := os.Getenv("VERSE_LIBRARY_PATH"); p != "" {
		return p
	}
	return vars.VerseLibraryPath
}

// loadLibraryLocked bootstraps the library from the embedded starter seed on
// first run. Callers must hold mu.
func loadLibraryLocked() {
	if libLoaded {
		return
	}
	libLoaded = true
	b, err := os.ReadFile(libraryPath())
	if err != nil || len(bytes.TrimSpace(b)) == 0 {
		// Missing OR empty file (docker/entrypoint.sh pre-creates empty
		// config files in the data volume): bootstrap from the embedded
		// starter seed. Other read errors are logged and leave an empty
		// library rather than clobbering anything.
		if err != nil && !os.IsNotExist(err) {
			logger.Println("MemoryVerse: cannot read verse library: " + err.Error())
			return
		}
		library = nil
		if err := json.Unmarshal(seedJSON, &library); err != nil {
			logger.Println("MemoryVerse: embedded seed is corrupt: " + err.Error())
			library = nil
			return
		}
		logger.Println("MemoryVerse: created verse library with " + strconv.Itoa(len(library)) + " starter references")
		saveLibraryLocked()
		return
	}
	if err := json.Unmarshal(b, &library); err != nil {
		logger.Println("MemoryVerse: verse library JSON is invalid, starting empty: " + err.Error())
		library = nil
		return
	}
}

func saveLibraryLocked() error {
	b, err := json.MarshalIndent(library, "", " ")
	if err != nil {
		return err
	}
	return vars.WriteFileAtomic(libraryPath(), b, 0600)
}

// librarySnapshot returns a copy of the loaded library.
func librarySnapshot() []Verse {
	mu.Lock()
	defer mu.Unlock()
	loadLibraryLocked()
	out := make([]Verse, len(library))
	copy(out, library)
	return out
}
