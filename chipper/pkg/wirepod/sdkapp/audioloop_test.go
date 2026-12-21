package sdkapp

import (
	"errors"
	"testing"
	"time"
)

func TestStreamAudioSinglePass(t *testing.T) {
	chunks := [][]byte{{1}, {2}, {3}}
	var sent [][]byte
	err := streamAudio(chunks, false,
		func(c []byte) error { sent = append(sent, c); return nil },
		func(time.Duration) {},
		nil, // no done channel: never cancelled
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sent) != 3 {
		t.Fatalf("expected 3 chunks sent once, got %d", len(sent))
	}
}

func TestStreamAudioLoopsUntilDone(t *testing.T) {
	chunks := [][]byte{{1}, {2}}
	done := make(chan struct{})
	sent := 0
	// close done after the 5th chunk: passes 1 (2 chunks), pass 2 (2 more),
	// then mid-pass-3 the helper must observe done and stop
	err := streamAudio(chunks, true,
		func([]byte) error {
			sent++
			if sent == 5 {
				close(done)
			}
			return nil
		},
		func(time.Duration) {},
		done,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if sent > 5 {
		t.Fatalf("expected to stop at 5 chunks, sent %d", sent)
	}
	if sent < 3 {
		t.Fatalf("expected to send at least a full extra pass, sent %d", sent)
	}
}

func TestStreamAudioSendErrorPropagates(t *testing.T) {
	chunks := [][]byte{{1}, {2}}
	boom := errors.New("stream broke")
	err := streamAudio(chunks, true,
		func([]byte) error { return boom },
		func(time.Duration) {},
		nil,
	)
	if !errors.Is(err, boom) {
		t.Fatalf("expected send error to propagate, got %v", err)
	}
}

func TestStreamAudioDoneBeforeStart(t *testing.T) {
	done := make(chan struct{})
	close(done)
	sent := 0
	err := streamAudio([][]byte{{1}}, true,
		func([]byte) error { sent++; return nil },
		func(time.Duration) {},
		done,
	)
	if err != nil || sent != 0 {
		t.Fatalf("expected clean stop before sending, err=%v sent=%d", err, sent)
	}
}

func TestRegistryPlayingAndCancel(t *testing.T) {
	// clean up any state from other tests
	cancelAudioStream("REGTEST")

	if AudioPlaying("REGTEST") {
		t.Fatal("expected nothing playing initially")
	}
	if CancelAudio("REGTEST") {
		t.Fatal("cancel with no active stream should report false")
	}

	done := make(chan struct{})
	registerAudioStream("REGTEST", done)
	if !AudioPlaying("REGTEST") {
		t.Fatal("expected stream to be registered as playing")
	}
	select {
	case <-done:
		t.Fatal("stream should not be cancelled yet")
	default:
	}
	if !CancelAudio("REGTEST") {
		t.Fatal("cancel of active stream should report true")
	}
	select {
	case <-done:
	default:
		t.Fatal("cancel should close the done channel")
	}
	if AudioPlaying("REGTEST") {
		t.Fatal("stream should be gone after cancel")
	}
	if CancelAudio("REGTEST") {
		t.Fatal("double cancel should report false")
	}
}
