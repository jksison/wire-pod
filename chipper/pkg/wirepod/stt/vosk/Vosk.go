package wirepod_vosk

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	vosk "github.com/kercre123/vosk-api/go"
	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	sr "github.com/kercre123/wire-pod/chipper/pkg/wirepod/speechrequest"
)

var GrammerEnable bool = false

var Name string = "vosk"

var model *vosk.VoskModel
var recsmu sync.Mutex

var grmRecs []ARec
var gpRecs []ARec

var modelLoaded bool

type ARec struct {
	InUse bool
	Rec   *vosk.VoskRecognizer
}

var Grammer string

func Init() error {
	if os.Getenv("VOSK_WITH_GRAMMER") == "true" {
		fmt.Println("Initializing vosk with grammer optimizations")
		GrammerEnable = true
	}
	if vars.Config().PastInitialSetup {
		vosk.SetLogLevel(-1)
		// Tear down any previous model/recognizers and publish the new ones while
		// holding recsmu, so an in-flight getRec/releaseRec (from a speech
		// request goroutine) can't observe a half-swapped model or freed
		// recognizer. The expensive NewModel() load happens before we take the
		// lock; only the free-and-swap critical section is serialized.
		sttLanguage := vars.Config().STT.Language
		if len(sttLanguage) == 0 {
			sttLanguage = "en-US"
		}
		modelPath := filepath.Join(vars.VoskModelPath, sttLanguage, "model")
		if _, err := os.Stat(modelPath); err != nil {
			fmt.Println("Path does not exist: " + modelPath)
			return err
		}
		logger.Println("Opening VOSK model (" + modelPath + ")")
		aModel, err := vosk.NewModel(modelPath)
		if err != nil {
			log.Fatal(err)
			return err
		}

		recsmu.Lock()
		if modelLoaded {
			logger.Println("A model was already loaded, freeing all recognizers and model")
			for ind := range grmRecs {
				grmRecs[ind].Rec.Free()
			}
			for ind := range gpRecs {
				gpRecs[ind].Rec.Free()
			}
			gpRecs = []ARec{}
			grmRecs = []ARec{}
			if model != nil {
				model.Free()
			}
		}
		model = aModel
		if GrammerEnable {
			logger.Println("Initializing grammer list")
			Grammer = GetGrammerList(vars.Config().STT.Language)
		}

		logger.Println("Initializing VOSK recognizers")
		if GrammerEnable {
			grmRecognizer, err := vosk.NewRecognizerGrm(aModel, 16000.0, Grammer)
			if err != nil {
				recsmu.Unlock()
				log.Fatal(err)
			}
			grmRecs = append(grmRecs, ARec{Rec: grmRecognizer, InUse: false})
		}
		gpRecognizer, err := vosk.NewRecognizer(aModel, 16000.0)
		if err != nil {
			recsmu.Unlock()
			log.Fatal(err)
		}
		gpRecs = append(gpRecs, ARec{Rec: gpRecognizer, InUse: false})
		modelLoaded = true
		recsmu.Unlock()
		logger.Println("VOSK initiated successfully")
		runTest()
	}
	return nil
}

func runTest() {
	// make sure recognizer is all loaded into RAM
	logger.Println("Running recognizer test")
	var withGrm bool
	if GrammerEnable {
		logger.Println("Using grammer-optimized recognizer")
		withGrm = true
	} else {
		logger.Println("Using general recognizer")
		withGrm = false
	}
	rec, recind := getRec(withGrm)
	if rec == nil {
		logger.Println("Vosk test skipped: no recognizer available")
		return
	}
	sttTestPath := "./stttest.pcm"
	if runtime.GOOS == "android" {
		sttTestPath = vars.AndroidPath + "/static/stttest.pcm"
	}
	pcmBytes, _ := os.ReadFile(sttTestPath)
	var micData [][]byte
	cTime := time.Now()
	micData = sr.SplitVAD(pcmBytes)
	for _, sample := range micData {
		rec.AcceptWaveform(sample)
	}
	var jres map[string]interface{}
	json.Unmarshal([]byte(rec.FinalResult()), &jres)
	releaseRec(withGrm, recind)
	transcribedText := jres["text"].(string)
	tTime := time.Now().Sub(cTime)
	logger.Println("Text (from test):", transcribedText)
	if tTime.Seconds() > 3 {
		logger.Println("Vosk test took a while, performance may be degraded. (" + fmt.Sprint(tTime) + ")")
	}
	logger.Println("Vosk test successful! (Took " + fmt.Sprint(tTime) + ")")

}

// getRec returns a free recognizer (marking it in use) or allocates a new one.
//
// Concurrency: this is called from every speech-request goroutine, and the
// shared `model` pointer can be freed/replaced by Init() on a model reload.
// Recognizer creation therefore MUST happen while holding recsmu, and the
// model pointer must be snapshotted under the same lock. The previous version
// dropped the lock mid-function (a manual Unlock around a deferred Unlock) and
// built recognizers outside it, so two concurrent requests could both enter
// vosk.NewRecognizer on the same model — vosk/kaldi is not thread-safe for
// concurrent recognizer creation, which segfaulted inside UpdateGrammarFst.
// Creating a recognizer is fast, so holding the lock for the whole operation
// is the simplest correct fix.
func getRec(withGrm bool) (*vosk.VoskRecognizer, int) {
	recsmu.Lock()
	defer recsmu.Unlock()

	// Reuse an idle recognizer if one is available.
	if withGrm && GrammerEnable {
		for ind := range grmRecs {
			if !grmRecs[ind].InUse {
				grmRecs[ind].InUse = true
				return grmRecs[ind].Rec, ind
			}
		}
	} else {
		for ind := range gpRecs {
			if !gpRecs[ind].InUse {
				gpRecs[ind].InUse = true
				return gpRecs[ind].Rec, ind
			}
		}
	}

	// No idle recognizer: allocate one. Snapshot the model under the lock so a
	// concurrent Init() reload can't swap it out from under us mid-creation.
	m := model
	if m == nil {
		logger.Println("Vosk getRec: model not loaded yet")
		return nil, -1
	}
	var newRec *vosk.VoskRecognizer
	var err error
	if withGrm && GrammerEnable {
		newRec, err = vosk.NewRecognizerGrm(m, 16000.0, Grammer)
	} else {
		newRec, err = vosk.NewRecognizer(m, 16000.0)
	}
	if err != nil || newRec == nil {
		logger.Println("Vosk getRec: failed to create recognizer: " + fmt.Sprint(err))
		return nil, -1
	}
	newrec := ARec{InUse: true, Rec: newRec}
	if withGrm && GrammerEnable {
		grmRecs = append(grmRecs, newrec)
		return grmRecs[len(grmRecs)-1].Rec, len(grmRecs) - 1
	}
	gpRecs = append(gpRecs, newrec)
	return gpRecs[len(gpRecs)-1].Rec, len(gpRecs) - 1
}

// releaseRec marks a recognizer idle again. Must hold recsmu because the
// backing slice can be appended to (or reset by Init) concurrently.
func releaseRec(withGrm bool, ind int) {
	if ind < 0 {
		return
	}
	recsmu.Lock()
	defer recsmu.Unlock()
	if withGrm && GrammerEnable {
		if ind < len(grmRecs) {
			grmRecs[ind].InUse = false
		}
	} else if ind < len(gpRecs) {
		gpRecs[ind].InUse = false
	}
}

func STT(req sr.SpeechRequest) (string, error) {
	logger.Println("(Bot " + req.Device + ", Vosk) Processing...")
	var withGrm bool
	if (vars.Config().Knowledge.IntentGraph || req.IsKG) || !GrammerEnable {
		logger.Println("Using general recognizer")
		withGrm = false
	} else {
		logger.Println("Using grammer-optimized recognizer")
		withGrm = true
	}
	rec, recind := getRec(withGrm)
	if rec == nil {
		return "", errors.New("vosk: no recognizer available")
	}
	rec.SetWords(1)
	rec.AcceptWaveform(req.FirstReq)
	req.DetectEndOfSpeech()
	for {
		chunk, err := req.GetNextStreamChunk()
		if err != nil {
			// Vector firmware force-closes the mic stream after ~6s of audio (kStreamingTimeout_ms).
			// Treat that as end of speech and transcribe whatever was captured instead of discarding it.
			if errors.Is(err, io.EOF) {
				logger.Println("(Bot " + req.Device + ") Stream closed by robot; using captured audio.")
				break
			}
			return "", err
		}
		speechIsDone, doProcess := req.DetectEndOfSpeech()
		if doProcess {
			rec.AcceptWaveform(chunk)
		}
		if speechIsDone {
			break
		}
	}
	var jres map[string]interface{}
	json.Unmarshal([]byte(rec.FinalResult()), &jres)
	releaseRec(withGrm, recind)
	transcribedText := jres["text"].(string)
	logger.Println("Bot " + req.Device + " Transcribed text: " + transcribedText)
	return transcribedText, nil
}
