package processreqs

import (
	"errors"
	"fmt"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	sr "github.com/kercre123/wire-pod/chipper/pkg/wirepod/speechrequest"
	ttr "github.com/kercre123/wire-pod/chipper/pkg/wirepod/ttr"
)

// Server stores the config
type Server struct{}

var VoiceProcessor = ""

type JsonIntent struct {
	Name              string   `json:"name"`
	Keyphrases        []string `json:"keyphrases"`
	RequireExactMatch bool     `json:"requiresexact"`
}

var sttLanguage string = "en-US"

// speech-to-text
var sttHandler func(sr.SpeechRequest) (string, error)

// speech-to-intent (rhino)
var stiHandler func(sr.SpeechRequest) (string, map[string]string, error)

var isSti bool = false

// errSttNotReady is returned when no speech-to-text handler was ever wired up.
// New() bails out before assigning sttHandler/stiHandler whenever the STT
// backend fails to initialize (most commonly a missing whisper.cpp model), and
// calling a nil func value panics the request goroutine. That used to take down
// every StreamingIntentGraph call as soon as the robot opened a voice session,
// so all request handlers must go through the accessors below instead of using
// the function values directly.
var errSttNotReady = errors.New("speech recognition is not initialized")

func sttFunc() (func(sr.SpeechRequest) (string, error), error) {
	if sttHandler == nil {
		return nil, errSttNotReady
	}
	return sttHandler, nil
}

func stiFunc() (func(sr.SpeechRequest) (string, map[string]string, error), error) {
	if stiHandler == nil {
		return nil, errSttNotReady
	}
	return stiHandler, nil
}

// sttNotReadyMessage is spoken by Vector when a voice request arrives but the
// handler is missing, so the failure isn't a silent dead mic.
func sttNotReadyMessage() string {
	return "Voice recognition isn't set up yet. Please open the setup page and finish the speech configuration."
}

func ReloadVosk() {
	if vars.Config().STT.Service == "vosk" || vars.Config().STT.Service == "whisper.cpp" {
		// Capture the outcome: without this, a failed re-init (model still
		// missing) left the previous state untouched and the user had no idea why
		// voice stayed dead after pressing restart in the setup page.
		if err := vars.SttInitFunc(); err != nil {
			vars.SetSttUnavailable(err)
			logger.Println("Voice processor reloaded, but speech is unavailable: " + err.Error())
			return
		}
		vars.SetSttUnavailable(nil)
		logger.Println("Voice processor reloaded successfully.")
		vars.IntentList, _ = vars.LoadIntents()
	}
}

// New returns a new server
func New(InitFunc func() error, SttHandler interface{}, voiceProcessor string) (*Server, error) {

	// Decide the TTS language
	if voiceProcessor != "vosk" && voiceProcessor != "whisper.cpp" && voiceProcessor != "whisper" {
		vars.UpdateConfig(func(c *vars.APIConfig) {
			c.STT.Language = "en-US"
		})
	}
	sttLanguage = vars.Config().STT.Language
	vars.IntentList, _ = vars.LoadIntents()
	logger.Println("Initiating " + voiceProcessor + " voice processor with language " + sttLanguage)
	vars.SttInitFunc = InitFunc
	err := InitFunc()
	if err != nil {
		// A failed STT backend must NOT take down the whole pod. Historically
		// this returned here, which meant BeginWirepodSpecific failed, which
		// meant StartChipper() was never called and the robot-facing port 8084
		// never opened — so a missing speech model silently broke Vector's
		// connection under a misleading "wire-pod is not setup" message.
		//
		// Instead: leave sttHandler/stiHandler nil, record the reason, and let
		// startup continue. Voice requests then answer with the spoken
		// sttNotReadyMessage() below rather than panicking on a nil func value,
		// and every other feature (robot auth, jdocs, mDNS, REST) works.
		sttHandler = nil
		stiHandler = nil
		isSti = false
		vars.SetSttUnavailable(err)
		logger.Println("----------------------------------------------------------------")
		logger.Println("VOICE RECOGNITION IS DISABLED. Everything else still works.")
		logger.Println("Reason: " + err.Error())
		logger.Println("Vector can still connect and be controlled; it just cannot")
		logger.Println("understand spoken commands until speech is configured.")
		logger.Println("----------------------------------------------------------------")
	}

	// SttHandler can either be `func(sr.SpeechRequest) (string, error)` or `func (sr.SpeechRequest) (string, map[string]string, error)`
	// second one exists to accomodate Rhino

	// check function type
	if str, is := SttHandler.(func(sr.SpeechRequest) (string, error)); is {
		sttHandler = str
	} else if str, is := SttHandler.(func(sr.SpeechRequest) (string, map[string]string, error)); is {
		stiHandler = str
		isSti = true
	} else {
		return nil, fmt.Errorf("stthandler not of correct type")
	}

	// Initiating the chosen voice processor and load intents from json
	VoiceProcessor = voiceProcessor

	// Load plugins
	ttr.LoadPlugins()

	return &Server{}, err
}
