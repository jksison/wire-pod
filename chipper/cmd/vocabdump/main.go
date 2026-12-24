// Command vocabdump prints the whisper initial prompt exactly as chipper
// builds it (core terms + STT_VOCAB extras). It exists so a deployed build can
// be verified without trying to parse Go string blobs out of an ELF binary —
// Go concatenates strings with no separators, so grepping for a substring is
// unreliable.
//
// Run from the chipper/ directory:
//
//	go run ./cmd/vocabdump
package main

import (
	"fmt"
	"os"

	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/stt/sttvocab"
)

func main() {
	p := sttvocab.BiasPrompt(sttvocab.ParseExtraVocab(os.Getenv("STT_VOCAB")))
	fmt.Printf("%s\n[%d/%d runes]\n", p, len([]rune(p)), sttvocab.MaxPromptRunes)
}
