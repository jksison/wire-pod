package vars

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/kercre123/wire-pod/chipper/pkg/logger"
)

// a way to create a JSON configuration for wire-pod, rather than the use of env vars

var ApiConfigPath = "./apiConfig.json"

var (
	cfgMu  sync.RWMutex
	apiCfg APIConfig
)

type APIConfig struct {
	Weather struct {
		Enable   bool   `json:"enable"`
		Provider string `json:"provider"`
		Key      string `json:"key"`
		Unit     string `json:"unit"`
	} `json:"weather"`
	Knowledge struct {
		Enable                 bool    `json:"enable"`
		Provider               string  `json:"provider"`
		Key                    string  `json:"key"`
		ID                     string  `json:"id"`
		Model                  string  `json:"model"`
		IntentGraph            bool    `json:"intentgraph"`
		RobotName              string  `json:"robotName"`
		OpenAIPrompt           string  `json:"openai_prompt"`
		OpenAIVoice            string  `json:"openai_voice"`
		OpenAIVoiceWithEnglish bool    `json:"openai_voice_with_english"`
		SaveChat               bool    `json:"save_chat"`
		CommandsEnable         bool    `json:"commands_enable"`
		Endpoint               string  `json:"endpoint"`
		TopP                   float32 `json:"top_p"`
		Temperature            float32 `json:"temp"`
	} `json:"knowledge"`
	STT struct {
		Service  string `json:"provider"`
		Language string `json:"language"`
		// PauseToleranceMs: how much silence (ms) ends an utterance.
		// Higher values survive breath pauses in long commands; the robot's
		// ~6s streaming cap bounds the latency. Default 500.
		PauseToleranceMs int `json:"pause_tolerance_ms"`
		// NOTE: the KEEP_SESSION_OPEN experiment toggle is intentionally NOT
		// stored here — it is read from the environment at call time only, so
		// it can never outlive its env var across restarts.
	} `json:"STT"`
	Server struct {
		// false for ip, true for escape pod
		EPConfig bool   `json:"epconfig"`
		Port     string `json:"port"`
	} `json:"server"`
	MemoryVerse struct {
		// IANA timezone used for "today"/"yesterday", spoken dates, and the
		// 60-day reading-history window. Empty defaults to America/Toronto.
		// Env override: VERSE_TIMEZONE.
		Timezone string `json:"timezone"`
	} `json:"memory_verse"`
	HasReadFromEnv   bool `json:"hasreadfromenv"`
	PastInitialSetup bool `json:"pastinitialsetup"`
}

func Config() APIConfig {
	cfgMu.RLock()
	defer cfgMu.RUnlock()
	return apiCfg
}

func UpdateConfig(fn func(c *APIConfig)) {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	fn(&apiCfg)
}

func WriteConfigToDisk() {
	logger.Println("Configuration changed, writing to disk")
	cfgMu.Lock()
	defer cfgMu.Unlock()
	writeBytes, _ := json.Marshal(apiCfg)
	WriteFileAtomic(ApiConfigPath, writeBytes, 0600)
}

func CreateConfigFromEnv() {
	// if no config exists, create it
	if os.Getenv("WEATHERAPI_ENABLED") == "true" {
		apiCfg.Weather.Enable = true
		apiCfg.Weather.Provider = os.Getenv("WEATHERAPI_PROVIDER")
		apiCfg.Weather.Key = os.Getenv("WEATHERAPI_KEY")
		apiCfg.Weather.Unit = os.Getenv("WEATHERAPI_UNIT")
	} else {
		apiCfg.Weather.Enable = false
	}
	if os.Getenv("KNOWLEDGE_ENABLED") == "true" {
		apiCfg.Knowledge.Enable = true
		apiCfg.Knowledge.Provider = os.Getenv("KNOWLEDGE_PROVIDER")
		if os.Getenv("KNOWLEDGE_PROVIDER") == "houndify" {
			apiCfg.Knowledge.ID = os.Getenv("KNOWLEDGE_ID")
		}
		apiCfg.Knowledge.Key = os.Getenv("KNOWLEDGE_KEY")
	} else {
		apiCfg.Knowledge.Enable = false
	}
	WriteSTT()
	apiCfg.HasReadFromEnv = true
	writeBytes, _ := json.Marshal(apiCfg)
	WriteFileAtomic(ApiConfigPath, writeBytes, 0600)
}

func WriteSTT() {
	// was not part of the original code, so this is its own function
	// launched if stt not found in config
	apiCfg.STT.Service = os.Getenv("STT_SERVICE")
	if os.Getenv("STT_SERVICE") == "vosk" || os.Getenv("STT_SERVICE") == "whisper.cpp" {
		apiCfg.STT.Language = os.Getenv("STT_LANGUAGE")
	}
	if v := os.Getenv("STT_PAUSE_TOLERANCE_MS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			apiCfg.STT.PauseToleranceMs = n
		}
	}
}

// EnvBoolSetting parses an environment value that toggles a setting.
// Exported so packages outside vars (e.g. ttr's session toggle) can read
// env-only flags with identical semantics.
// The first return is false when the variable is unset or unrecognised,
// meaning "leave the configured/default value alone".
func EnvBoolSetting(v string) (set bool, val bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "":
		return false, false
	case "true", "1", "yes", "on":
		return true, true
	default:
		return true, false
	}
}

func ReadConfig() {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	if _, err := os.Stat(ApiConfigPath); err != nil {
		CreateConfigFromEnv()
		logger.Println("API config JSON created")
	} else {
		// read config
		configBytes, err := os.ReadFile(ApiConfigPath)
		if err != nil {
			apiCfg.Knowledge.Enable = false
			apiCfg.Weather.Enable = false
			logger.Println("Failed to read API config file")
			logger.Println(err)
			return
		}
		err = json.Unmarshal(configBytes, &apiCfg)
		if err != nil {
			apiCfg.Knowledge.Enable = false
			apiCfg.Weather.Enable = false
			logger.Println("Failed to unmarshal API config JSON")
			logger.Println(err)
			return
		}
		// stt service is the only thing controlled by shell
		if apiCfg.STT.Service != os.Getenv("STT_SERVICE") {
			WriteSTT()
		}
		// env can also override the pause tolerance on an existing config
		if v := os.Getenv("STT_PAUSE_TOLERANCE_MS"); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 && apiCfg.STT.PauseToleranceMs != n {
				apiCfg.STT.PauseToleranceMs = n
			}
		}

		if !apiCfg.HasReadFromEnv {
			if apiCfg.Server.Port != os.Getenv("DDL_RPC_PORT") {
				apiCfg.HasReadFromEnv = true
				apiCfg.PastInitialSetup = true
			}
		}

		if apiCfg.Knowledge.Model == "meta-llama/Llama-2-70b-chat-hf" {
			logger.Println("Setting Together model to Llama3")
			apiCfg.Knowledge.Model = "meta-llama/Llama-3-70b-chat-hf"
		}

		writeBytes, _ := json.Marshal(apiCfg)
		WriteFileAtomic(ApiConfigPath, writeBytes, 0600)
		logger.Println("API config successfully read")
	}
}
