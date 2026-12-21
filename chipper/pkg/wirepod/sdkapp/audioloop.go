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

// cancelAudioStream stops the looping stream playing on this bot, if any.
func cancelAudioStream(esn string) {
	audioStreamsMu.Lock()
	defer audioStreamsMu.Unlock()
	if ch, ok := audioStreams[esn]; ok {
		close(ch)
		delete(audioStreams, esn)
	}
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
