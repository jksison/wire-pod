package wirepod_whispercpp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	whisper "github.com/kercre123/whisper.cpp/bindings/go"
	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	sr "github.com/kercre123/wire-pod/chipper/pkg/wirepod/speechrequest"
	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/stt/sttvocab"
)

var Name string = "whisper.cpp"

var context *whisper.Context
var params whisper.Params

// The whisper.cpp C context is not thread-safe: two concurrent Whisper_full
// calls on the shared state corrupt ggml tensors and abort the whole process
// (GGML_ASSERT "tensor read out of bounds" -> SIGABRT). Sessions overlap when
// a new query arrives while a previous transcription is still running (seconds
// to tens of seconds on CPU), so serialize every transcription. Callers simply
// wait; their captured audio is already buffered in the request.
var fullMu sync.Mutex

func padPCM(data []byte) []byte {
	const sampleRate = 16000
	const minDurationMs = 1020
	const minDurationSamples = sampleRate * minDurationMs / 1000
	const bytesPerSample = 2

	currentSamples := len(data) / bytesPerSample

	if currentSamples >= minDurationSamples {
		return data
	}

	logger.Println("Padding audio data to be 1000ms")

	paddingSamples := minDurationSamples - currentSamples
	paddingBytes := make([]byte, paddingSamples*bytesPerSample)

	return append(data, paddingBytes...)
}

func Init() error {
	whispModel := os.Getenv("WHISPER_MODEL")
	if whispModel == "" {
		logger.Println("WHISPER_MODEL not defined, assuming tiny")
		whispModel = "tiny"
	} else {
		whispModel = strings.TrimSpace(whispModel)
	}
	var sttLanguage string
	if len(vars.Config().STT.Language) == 0 {
		sttLanguage = "en"
	} else {
		sttLanguage = strings.Split(vars.Config().STT.Language, "-")[0]
	}

	modelPath := filepath.Join(vars.WhisperModelPath, "ggml-"+whispModel+".bin")
	if _, err := os.Stat(modelPath); err != nil {
		logger.Println("Model does not exist: " + modelPath)
		return err
	}
	logger.Println("Opening Whisper model (" + modelPath + ")")
	//logger.Println(whisper.Whisper_print_system_info())
	context = whisper.Whisper_init(modelPath)
	// Beam search (WHISPER_BEAM_SIZE>1) trades latency for accuracy; greedy
	// stays the default. Either way, seed the decoder with wire-pod's domain
	// vocabulary so custom-feature words survive transcription.
	strategy := whisper.SAMPLING_GREEDY
	if beamSize, err := strconv.Atoi(strings.TrimSpace(os.Getenv("WHISPER_BEAM_SIZE"))); err == nil && beamSize > 1 {
		strategy = whisper.SAMPLING_BEAM_SEARCH
		params = context.Whisper_full_default_params(whisper.SamplingStrategy(strategy))
		params.SetBeamSize(beamSize)
		logger.Println("Whisper beam search enabled, beam size " + strconv.Itoa(beamSize))
	} else {
		params = context.Whisper_full_default_params(whisper.SamplingStrategy(strategy))
	}
	params.SetInitialPrompt(sttvocab.BiasPrompt(sttvocab.ParseExtraVocab(os.Getenv("STT_VOCAB"))))
	params.SetTranslate(false)
	params.SetPrintSpecial(false)
	params.SetPrintProgress(false)
	params.SetPrintRealtime(false)
	params.SetPrintTimestamps(false)
	params.SetThreads(runtime.NumCPU())
	params.SetNoContext(true)
	params.SetSingleSegment(true)
	params.SetLanguage(context.Whisper_lang_id(sttLanguage))
	return nil
}

func STT(req sr.SpeechRequest) (string, error) {
	logger.Println("(Bot " + req.Device + ", Whisper) Processing...")
	speechIsDone := false
	var err error
	for {
		_, err = req.GetNextStreamChunk()
		if err != nil {
			// Vector firmware force-closes the mic stream after ~6s of audio (kStreamingTimeout_ms).
			// Treat that as end of speech and transcribe whatever was captured instead of discarding it.
			if errors.Is(err, io.EOF) {
				logger.Println("(Bot " + req.Device + ") Stream closed by robot; using captured audio.")
				break
			}
			return "", err
		}
		// has to be split into 320 []byte chunks for VAD
		speechIsDone, _ = req.DetectEndOfSpeech()
		if speechIsDone {
			break
		}
	}
	transcribedText, err := process(BytesToFloat32Buffer(padPCM(req.DecodedMicData)))
	if err != nil {
		return "", err
	}
	transcribedText = strings.ToLower(transcribedText)
	// captured-audio duration helps diagnose truncation: ~6000ms means the
	// firmware streaming timeout cut us off; much less means early VAD end
	logger.Println("Bot " + req.Device + " captured " + fmt.Sprint(len(req.DecodedMicData)/32) +
		"ms of audio. Transcribed text: " + transcribedText)
	return transcribedText, nil
}

func process(data []float32) (string, error) {
	queueStart := time.Now()
	fullMu.Lock()
	if waited := time.Since(queueStart); waited > time.Second {
		logger.Println("(whisper.cpp) transcription waited " + waited.String() + " for a previous request to finish")
	}
	defer fullMu.Unlock()
	var transcribedText string
	context.Whisper_full(params, data, nil, func(_ int) {
		transcribedText = strings.TrimSpace(context.Whisper_full_get_segment_text(0))
	}, nil)
	return transcribedText, nil
}

func BytesToFloat32Buffer(buf []byte) []float32 {
	newB := make([]float32, len(buf)/2)
	factor := math.Pow(2, float64(16)-1)
	for i := 0; i < len(buf)/2; i++ {
		newB[i] = float32(float64(int16(binary.LittleEndian.Uint16(buf[i*2:]))) / factor)
	}
	return newB
}
