package sdkapp

import (
	"sync"
	"time"
)

// chunkDelay paces outgoing audio chunks to roughly real time
// (1024 bytes of 8 kHz 16-bit mono PCM is ~64 ms of audio).
const chunkDelay = 60 * time.Millisecond

// streamAudio sends chunks via send, repeating while loop is true until the
// done channel is closed. wait paces the stream (injectable for tests); a nil
// done channel means "never cancelled". Send errors are returned immediately.
func streamAudio(chunks [][]byte, loop bool, send func(chunk []byte) error, wait func(time.Duration), done <-chan struct{}) error {
	for {
		select {
		case <-done:
			return nil
		default:
		}
		for _, chunk := range chunks {
			select {
			case <-done:
				return nil
			default:
			}
			if err := send(chunk); err != nil {
				return err
			}
			wait(chunkDelay)
		}
		if !loop {
			return nil
		}
	}
}

// active looping audio streams, keyed by bot serial
var (
	audioStreamsMu sync.Mutex
	audioStreams   = map[string]chan struct{}{}
)

func registerAudioStream(esn string, done chan struct{}) {
	audioStreamsMu.Lock()
	defer audioStreamsMu.Unlock()
	if prev, ok := audioStreams[esn]; ok {
		close(prev)
	}
	audioStreams[esn] = done
}

// cancelAudioStream stops the stream playing on this bot, if any.
func cancelAudioStream(esn string) {
	CancelAudio(esn)
}

// AudioPlaying reports whether this bot has an audio stream in flight.
func AudioPlaying(esn string) bool {
	audioStreamsMu.Lock()
	defer audioStreamsMu.Unlock()
	_, ok := audioStreams[esn]
	return ok
}

// CancelAudio interrupts whatever audio this bot is streaming and reports
// whether anything was actually playing. Used by the stop endpoint and by
// voice interrupts ("stop") routed through the assistant package.
func CancelAudio(esn string) bool {
	audioStreamsMu.Lock()
	defer audioStreamsMu.Unlock()
	ch, ok := audioStreams[esn]
	if !ok {
		return false
	}
	close(ch)
	delete(audioStreams, esn)
	return true
}

// unregisterAudioStream removes the stream only if it is still the current
// one for this bot (a newer playback may have replaced it).
func unregisterAudioStream(esn string, done chan struct{}) {
	audioStreamsMu.Lock()
	defer audioStreamsMu.Unlock()
	if ch, ok := audioStreams[esn]; ok && ch == done {
		delete(audioStreams, esn)
	}
}
