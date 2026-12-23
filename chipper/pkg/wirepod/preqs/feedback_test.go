package processreqs

import (
	"errors"
	"io"
	"testing"

	pb "github.com/digital-dream-labs/api/go/chipperpb"
	"github.com/kercre123/wire-pod/chipper/pkg/vtt"
	"github.com/kercre123/wire-pod/chipper/pkg/vars"
	sr "github.com/kercre123/wire-pod/chipper/pkg/wirepod/speechrequest"
	"github.com/soundhound/houndify-sdk-go"
	"google.golang.org/grpc"
)

// mockIGStream records what the failure paths send back to the robot and
// returns EOF on Recv so a hung stream can never stall a test.
type mockIGStream struct {
	grpc.ServerStream
	sent []*pb.IntentGraphResponse
}

func (m *mockIGStream) Send(r *pb.IntentGraphResponse) error {
	m.sent = append(m.sent, r)
	return nil
}

func (m *mockIGStream) Recv() (*pb.StreamingIntentGraphRequest, error) {
	return nil, io.EOF
}

type mockKGStream struct {
	grpc.ServerStream
	sent []*pb.KnowledgeGraphResponse
}

func (m *mockKGStream) Send(r *pb.KnowledgeGraphResponse) error {
	m.sent = append(m.sent, r)
	return nil
}

func (m *mockKGStream) Recv() (*pb.StreamingKnowledgeGraphRequest, error) {
	return nil, io.EOF
}

// mockIntentStream records legacy-intent responses and returns EOF on Recv.
type mockIntentStream struct {
	grpc.ServerStream
	sent []*pb.IntentResponse
}

func (m *mockIntentStream) Send(r *pb.IntentResponse) error {
	m.sent = append(m.sent, r)
	return nil
}

func (m *mockIntentStream) Recv() (*pb.StreamingIntentRequest, error) {
	return nil, io.EOF
}

// withTestDeps swaps in a stub STT handler and captures feedback speech.
// Restores package state on cleanup.
func withTestDeps(t *testing.T, stt func() (string, error)) *[]string {
	t.Helper()
	prevSTT, prevSpeak := sttHandler, speakFn
	var spoken []string
	sttHandler = func(sr.SpeechRequest) (string, error) { return stt() }
	speakFn = func(_, text string) error {
		spoken = append(spoken, text)
		return nil
	}
	t.Cleanup(func() {
		sttHandler, speakFn = prevSTT, prevSpeak
	})
	return &spoken
}

// withTestDepsSTI swaps in a stub speech-to-intent handler (the isSti path)
// and captures feedback speech. Restores package state on cleanup.
func withTestDepsSTI(t *testing.T, sti func() (string, map[string]string, error)) *[]string {
	t.Helper()
	prevSTI, prevIsSti, prevSpeak := stiHandler, isSti, speakFn
	var spoken []string
	stiHandler = func(sr.SpeechRequest) (string, map[string]string, error) { return sti() }
	isSti = true
	speakFn = func(_, text string) error {
		spoken = append(spoken, text)
		return nil
	}
	t.Cleanup(func() {
		stiHandler, isSti, speakFn = prevSTI, prevIsSti, prevSpeak
	})
	return &spoken
}

func TestProcessIntentGraphSttErrorSpeaksFeedback(t *testing.T) {
	spoken := withTestDeps(t, func() (string, error) { return "", errors.New("mic stream exploded") })
	stream := &mockIGStream{}
	req := &vtt.IntentGraphRequest{
		Device:   "TESTBOT",
		Session:  "testsession",
		Stream:   stream,
		FirstReq: &pb.StreamingIntentGraphRequest{},
	}

	_, err := (&Server{}).ProcessIntentGraph(req)
	if err != nil {
		t.Fatalf("ProcessIntentGraph returned error: %v", err)
	}
	if len(*spoken) != 1 || (*spoken)[0] != "Sorry, I didn't catch that." {
		t.Errorf("expected one 'didn't catch' feedback, got %v", *spoken)
	}
	if len(stream.sent) == 0 || stream.sent[0].IntentResult == nil || stream.sent[0].IntentResult.Action != "intent_system_noaudio" {
		t.Errorf("expected intent_system_noaudio response to robot, got %+v", stream.sent)
	}
}

func TestProcessIntentGraphEmptyTranscriptSpeaksFeedback(t *testing.T) {
	spoken := withTestDeps(t, func() (string, error) { return "   ", nil })
	stream := &mockIGStream{}
	req := &vtt.IntentGraphRequest{
		Device:   "TESTBOT",
		Session:  "testsession",
		Stream:   stream,
		FirstReq: &pb.StreamingIntentGraphRequest{},
	}

	_, err := (&Server{}).ProcessIntentGraph(req)
	if err != nil {
		t.Fatalf("ProcessIntentGraph returned error: %v", err)
	}
	if len(*spoken) != 1 || (*spoken)[0] != "Sorry, I didn't catch that." {
		t.Errorf("expected one 'didn't catch' feedback, got %v", *spoken)
	}
}

func TestStreamingKGSpeaksFeedbackOnSttFailure(t *testing.T) {
	for _, tc := range []struct {
		name string
		stt  func() (string, error)
	}{
		{"stt error", func() (string, error) { return "", errors.New("no audio") }},
		{"empty transcript", func() (string, error) { return "", nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			spoken := withTestDeps(t, tc.stt)
			stream := &mockKGStream{}
			req := &vtt.KnowledgeGraphRequest{
				Device:   "TESTBOT",
				Session:  "testsession",
				Stream:   stream,
				FirstReq: &pb.StreamingKnowledgeGraphRequest{},
			}
			speechReq := sr.ReqToSpeechRequest(req)

			msg := streamingKG(req, speechReq)
			if msg != "There was an error." {
				t.Errorf("expected error message returned, got %q", msg)
			}
			if len(*spoken) != 1 || (*spoken)[0] != "Sorry, I didn't catch that." {
				t.Errorf("expected one 'didn't catch' feedback, got %v", *spoken)
			}
			if len(stream.sent) != 0 {
				t.Errorf("expected nothing sent to robot on capture failure, got %+v", stream.sent)
			}
		})
	}
}

func TestProcessIntentStiErrorSpeaksFeedback(t *testing.T) {
	spoken := withTestDepsSTI(t, func() (string, map[string]string, error) {
		return "", nil, errors.New("inference exploded")
	})
	stream := &mockIntentStream{}
	req := &vtt.IntentRequest{
		Device:   "TESTBOT",
		Session:  "testsession",
		Stream:   stream,
		FirstReq: &pb.StreamingIntentRequest{},
	}

	_, err := (&Server{}).ProcessIntent(req)
	if err != nil {
		t.Fatalf("ProcessIntent returned error: %v", err)
	}
	if len(*spoken) != 1 || (*spoken)[0] != "Sorry, I didn't catch that." {
		t.Errorf("expected one 'didn't catch' feedback, got %v", *spoken)
	}
}

func TestProcessIntentGraphStiNotUnderstoodSpeaksFeedback(t *testing.T) {
	spoken := withTestDepsSTI(t, func() (string, map[string]string, error) {
		return "", nil, errors.New("inference not understood")
	})
	stream := &mockIGStream{}
	req := &vtt.IntentGraphRequest{
		Device:   "TESTBOT",
		Session:  "testsession",
		Stream:   stream,
		FirstReq: &pb.StreamingIntentGraphRequest{},
	}

	_, err := (&Server{}).ProcessIntentGraph(req)
	if err != nil {
		t.Fatalf("ProcessIntentGraph returned error: %v", err)
	}
	if len(*spoken) != 1 || (*spoken)[0] != "Sorry, I didn't understand that." {
		t.Errorf("expected one 'didn't understand' feedback, got %v", *spoken)
	}
}

func TestHoundifyKGEmptyResponseFallsBackToAudibleMessage(t *testing.T) {
	prevKnowledge := vars.Config().Knowledge
	vars.UpdateConfig(func(c *vars.APIConfig) {
		c.Knowledge.Enable = true
		c.Knowledge.Provider = "houndify"
	})
	prevStream := streamAudioToHoundify
	streamAudioToHoundify = func(sr.SpeechRequest, houndify.Client) string { return "" }
	t.Cleanup(func() {
		streamAudioToHoundify = prevStream
		vars.UpdateConfig(func(c *vars.APIConfig) {
			c.Knowledge = prevKnowledge
		})
	})

	got := houndifyKG(sr.SpeechRequest{Device: "TESTBOT", Session: "testsession"})
	if got != "Sorry, I didn't catch that." {
		t.Errorf("expected audible fallback for empty Houndify response, got %q", got)
	}
}