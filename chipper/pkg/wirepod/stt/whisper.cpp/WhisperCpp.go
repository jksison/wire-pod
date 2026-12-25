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

// bundledModelName returns the ggml-<model>.bin shipped inside the app bundle,
// or an error when this build does not include one. Bundled models are unpacked
// read-only under vars.BundledWhisperPath; we only ever copy from there.
func bundledModelName(model string) (string, error) {
	dir := vars.BundledWhisperPath
	if dir == "" {
		return "", errors.New("no bundled model directory configured")
	}
	name := "ggml-" + model + ".bin"
	path := filepath.Join(dir, name)
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("not present at %s", path)
	}
	// A zero-byte file means the bundle was truncated during packaging; treat
	// it as absent so we fall back to a clear "missing" error instead of a
	// confusing crash inside whisper_init.
	if info.Size() < 1024*1024 {
		return "", fmt.Errorf("%s is incomplete (%d bytes)", path, info.Size())
	}
	return path, nil
}

// provisionBundledModel copies the bundled model into the writable pod dir so
// speech works on a fresh install with no download. Returns the destination.
func provisionBundledModel(model string) (string, error) {
	src, err := bundledModelName(model)
	if err != nil {
		return "", err
	}
	dst := filepath.Join(vars.WhisperModelPath, filepath.Base(src))
	if err := os.MkdirAll(vars.WhisperModelPath, 0755); err != nil {
		return "", err
	}
	// Copy to a temp name then rename, so an interrupted copy can never leave a
	// half-written model that looks valid to the next stat() check.
	tmp := dst + ".part"
	if err := copyFile(src, tmp); err != nil {
		os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return "", err
	}
	return dst, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(dst)
		return err
	}
	return out.Close()
}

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

// Init prepares the speech engine.
//
// Loading a model is expensive: ggml-small.bin is ~466MB and Whisper_init takes
// several seconds on a phone. When that ran inline it blocked Android's main
// thread long enough for the OS to raise an "Application Not Responding" dialog
// and kill the process, which took the whole pod down with it. With
// WHISPER_ASYNC_INIT set (the Android default) Init returns immediately and the
// model is loaded on a background goroutine; STT calls block on that work until
// it finishes, so the first utterance just takes a moment instead of the app
// dying at boot.
func Init() error {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("WHISPER_ASYNC_INIT")), "true") {
		go func() {
			if err := loadModelBlocking(); err != nil {
				vars.SetSttUnavailable(err)
				logger.Println("----------------------------------------------------------------")
				logger.Println("VOICE RECOGNITION IS DISABLED. Everything else still works.")
				logger.Println("Reason: " + err.Error())
				logger.Println("----------------------------------------------------------------")
			} else {
				vars.SetSttUnavailable(nil)
				logger.Println("Voice recognition ready (model loaded in background)")
			}
		}()
		return nil
	}
	return loadModelBlocking()
}

// modelLoadMu serializes loads: a user tapping Restart twice must not start two
// multi-hundred-megabyte model loads at once.
var modelLoadMu sync.Mutex

// modelReady reports whether the model is already loaded (no wait needed).
func modelReady() bool {
	if context != nil {
		return true
	}
	// Try to acquire without blocking; if it's free, no load is in flight.
	if modelLoadMu.TryLock() {
		modelLoadMu.Unlock()
		return false
	}
	// A load is in progress; callers should wait on it.
	return false
}

func loadModelBlocking() error {
	modelLoadMu.Lock()
	defer modelLoadMu.Unlock()
	return doLoadModel()
}

func doLoadModel() error {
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
		logger.Println("Speech model not found at " + modelPath)
		// The model normally ships inside the app bundle and is unpacked to
		// vars.BundledWhisperPath on first launch; copy it into the writable
		// pod dir so voice works immediately with no download step.
		if bundled, berr := provisionBundledModel(whispModel); berr == nil {
			logger.Println("Installed bundled speech model to " + bundled)
		} else {
			// Never fail startup over this: return the reason so the caller can
			// disable voice and keep serving the robot, instead of aborting the
			// whole pod (which used to also block port 8084).
			return fmt.Errorf(
				"speech model ggml-%s.bin is missing from %s and was not included in this build (%v). "+
					"Voice commands are disabled, but robot connection/auth and all other features work normally. "+
					"To enable voice, place the model at the path above and press Restart.",
				whispModel, filepath.Dir(modelPath), berr)
		}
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
	capturedMs := len(req.DecodedMicData) / 32
	// Log the capture length *before* transcribing. Whisper on a phone takes
	// several seconds, so previously there was no evidence the step had even
	// started: if it returned empty text or was slow, the log simply ended at
	// "End of speech detected" with no explanation.
	logger.Println("(Bot " + req.Device + ") Captured " + fmt.Sprint(capturedMs) + "ms of audio; transcribing...")
	transcribedText, err := process(BytesToFloat32Buffer(padPCM(req.DecodedMicData)))
	if err != nil {
		logger.Println("(Bot " + req.Device + ") transcription failed: " + err.Error())
		return "", err
	}
	transcribedText = strings.ToLower(transcribedText)
	// captured-audio duration helps diagnose truncation: ~6000ms means the
	// firmware streaming timeout cut us off; much less means early VAD end.
	if strings.TrimSpace(transcribedText) == "" {
		logger.Println("(Bot "+req.Device+") Whisper returned EMPTY text from "+
			fmt.Sprint(capturedMs)+"ms of audio. If this is more than ~1s, the audio is "+
			"too quiet or corrupted.")
	}
	logger.Println("(Bot " + req.Device + ") Transcribed (" + fmt.Sprint(capturedMs) + "ms): " + transcribedText)
	return transcribedText, nil
}

func process(data []float32) (string, error) {
	// With async init the model may still be loading when the first utterance
	// arrives. Wait for the load rather than failing the user's request; the
	// mutex is only held for the duration of a load, never during transcription.
	if !modelReady() {
		logger.Println("(whisper.cpp) model still loading; waiting for it before transcribing")
		modelLoadMu.Lock()
		modelLoadMu.Unlock()
	}
	// context is only non-nil after a successful load. Report a plain error
	// instead of dereferencing nil inside cgo.
	if context == nil {
		return "", errors.New("whisper.cpp model is not loaded; place the .bin in " + vars.WhisperModelPath + " and reload voice from the setup page")
	}
	queueStart := time.Now()
	fullMu.Lock()
	if waited := time.Since(queueStart); waited > time.Second {
		logger.Println("(whisper.cpp) transcription waited " + waited.String() + " for a previous request to finish")
	}
	defer fullMu.Unlock()
	var transcribedText string
	decodeStart := time.Now()
	context.Whisper_full(params, data, nil, func(_ int) {
		transcribedText = strings.TrimSpace(context.Whisper_full_get_segment_text(0))
	}, nil)
	// Measure decode time: the robot only waits ~6s for a reply, so this number
	// is the difference between "works" and "the stream timed out".
	took := time.Since(decodeStart)
	logger.Println("(whisper.cpp) decoded in " + took.String() +
		" (audio " + fmt.Sprint(len(data)/16) + "ms)")
	if took > 5*time.Second {
		logger.Println("(whisper.cpp) WARNING: this is slower than the robot's ~6s response")
		logger.Println("(whisper.cpp) window; it will likely time out. Consider a smaller")
		logger.Println("(whisper.cpp) model (base/tiny) via WHISPER_MODEL.")
	}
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
