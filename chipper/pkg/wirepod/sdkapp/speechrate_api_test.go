package sdkapp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	"github.com/kercre123/wire-pod/chipper/pkg/wirepod/speechrate"
)

func TestSpeechRateEndpoints(t *testing.T) {
	vars.SpeechRatePath = t.TempDir() + "/speechRate.json"
	speechrate.Set(speechrate.Default)

	// set an out-of-range value: server clamps
	req := httptest.NewRequest("POST", "/api-sdk/set_speech_rate?rate=99", nil)
	w := httptest.NewRecorder()
	SdkapiHandler(w, req)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"rate":2`) {
		t.Fatalf("set_speech_rate(99): code=%d body=%q", w.Code, w.Body.String())
	}

	// garbage input rejected
	req = httptest.NewRequest("POST", "/api-sdk/set_speech_rate?rate=fast", nil)
	w = httptest.NewRecorder()
	SdkapiHandler(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for garbage rate, got %d", w.Code)
	}

	// get reflects current state
	req = httptest.NewRequest("GET", "/api-sdk/get_speech_rate", nil)
	w = httptest.NewRecorder()
	SdkapiHandler(w, req)
	if !strings.Contains(w.Body.String(), `"rate":2`) {
		t.Fatalf("get_speech_rate: body=%q", w.Body.String())
	}
}
