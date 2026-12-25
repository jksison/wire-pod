package processreqs

import (
	"context"
	"strings"

	"github.com/fforchino/vector-go-sdk/pkg/vectorpb"
	"github.com/kercre123/wire-pod/chipper/pkg/botconn"
	"github.com/kercre123/wire-pod/chipper/pkg/logger"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	"github.com/kercre123/wire-pod/chipper/pkg/vtt"
	sr "github.com/kercre123/wire-pod/chipper/pkg/wirepod/speechrequest"
	ttr "github.com/kercre123/wire-pod/chipper/pkg/wirepod/ttr"
)

// speakFeedback gives Vector an audible reaction so failures aren't silent.
// speakFn is indirected so tests can capture feedback without a robot connection.
var speakFn = func(esn, text string) error {
	return ttr.KGSim(esn, text)
}

func speakFeedback(esn, text string) {
	if err := speakFn(esn, text); err != nil {
		logger.Println("Failed to speak feedback: " + err.Error())
	}
}

// This is here for compatibility with 1.6 and older software
func (s *Server) ProcessIntent(req *vtt.IntentRequest) (*vtt.IntentResponse, error) {
	var successMatched bool
	speechReq := sr.ReqToSpeechRequest(req)
	var transcribedText string
	if !isSti {
		stt, sttErr := sttFunc()
		if sttErr != nil {
			logger.Println("Voice request rejected (no STT handler): " + sttErr.Error())
			logger.LogUI("Voice request rejected: " + sttNotReadyMessage())
			speakFeedback(req.Device, sttNotReadyMessage())
			return nil, nil
		}
		var err error
		transcribedText, err = stt(speechReq)
		if err != nil {
			ttr.IntentPass(req, "intent_system_noaudio", "voice processing error: "+err.Error(), map[string]string{"error": err.Error()}, true)
			speakFeedback(req.Device, "Sorry, I didn't catch that.")
			return nil, nil
		}
		if strings.TrimSpace(transcribedText) == "" {
			ttr.IntentPass(req, "intent_system_noaudio", "", map[string]string{}, false)
			speakFeedback(req.Device, "Sorry, I didn't catch that.")
			return nil, nil
		}
		successMatched = ttr.ProcessTextAll(req, transcribedText, vars.IntentList, speechReq.IsOpus)
	} else {
		sti, stiErr := stiFunc()
		if stiErr != nil {
			logger.Println("Voice request rejected (no STI handler): " + stiErr.Error())
			logger.LogUI("Voice request rejected: " + sttNotReadyMessage())
			speakFeedback(req.Device, sttNotReadyMessage())
			return nil, nil
		}
		intent, slots, err := sti(speechReq)
		if err != nil {
			if err.Error() == "inference not understood" {
				logger.Println("No intent was matched")
				ttr.IntentPass(req, "intent_system_unmatched", "voice processing error", map[string]string{"error": err.Error()}, true)
				speakFeedback(req.Device, "Sorry, I didn't understand that.")
				return nil, nil
			}
			logger.Println(err)
			ttr.IntentPass(req, "intent_system_noaudio", "voice processing error", map[string]string{"error": err.Error()}, true)
			speakFeedback(req.Device, "Sorry, I didn't catch that.")
			return nil, nil
		}
		ttr.ParamCheckerSlotsEnUS(req, intent, slots, speechReq.IsOpus, speechReq.Device)
		return nil, nil
	}
	if !successMatched {
		if vars.Config().Knowledge.IntentGraph && vars.Config().Knowledge.Enable {
			logger.Println("Making LLM request for device " + req.Device + "...")
			// show a thinking animation while the LLM works so the user knows Vector is processing
			if robot, err := botconn.Get(req.Device); err == nil {
				go robot.Conn.PlayAnimation(context.Background(), &vectorpb.PlayAnimationRequest{
					Animation: &vectorpb.Animation{
						Name: "anim_knowledgegraph_searching_01",
					},
					Loops: 3,
				})
			}
			_, err := ttr.StreamingKGSim(req, req.Device, transcribedText, false)
			if err != nil {
				logger.Println("LLM error: " + err.Error())
				logger.LogUI("LLM error: " + err.Error())
				ttr.IntentPass(req, "intent_system_unmatched", transcribedText, map[string]string{"": ""}, false)
				ttr.KGSim(req.Device, "There was an error getting a response from the L L M. Check the logs in the web interface.")
			}
			logger.Println("Bot " + speechReq.Device + " request served.")
			return nil, nil
		}
		logger.Println("No intent was matched.")
		ttr.IntentPass(req, "intent_system_unmatched", transcribedText, map[string]string{"": ""}, false)
		speakFeedback(req.Device, "Sorry, I didn't understand. You said: "+transcribedText)
		return nil, nil
	}
	logger.Println("Bot " + speechReq.Device + " request served.")
	return nil, nil
}
