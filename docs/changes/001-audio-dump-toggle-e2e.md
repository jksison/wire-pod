# E2E report: 001-audio-dump-toggle

## Iteration 1 — verdict: PASS (2026-12-25)

### Environment
- Host: Windows (no local Go toolchain) — all commands run in
  `golang:1.27.4-bookworm` Docker container with `libopus-dev`/`libopusfile-dev`
  installed, repo bind-mounted at `/repo`, working dir `/repo/chipper`.
- CGO enabled (speechrequest depends on webrtcvad + opus via cgo).

### Commands run
```sh
CGO_ENABLED=1 go build ./pkg/wirepod/speechrequest/          # compile check
CGO_ENABLED=1 go vet ./pkg/wirepod/speechrequest/            # vet clean
CGO_ENABLED=1 go test ./pkg/wirepod/speechrequest/ ./pkg/wirepod/assistant/ ./pkg/wirepod/ttr/
```

### AC ledger
| # | Criterion | Evidence | Verdict |
|---|---|---|---|
| 1 | Env unset → zero behavior change, no files | `TestAudioDumpDisabledByDefault` PASS; `audioDumpEnabled()` returns "" and `writeAudioDump` is a no-op (verified: no dumpFile, no dir entry) | met |
| 2 | Env set → one .pcm per utterance with correct name/content | `TestAudioDumpWritesPCMFile` PASS: 2 chunks → 1 file `<UTC>-00802d1e.pcm`, byte-exact length (2×320), closed by `finishAudioDump` | met |
| 3 | PCM is playable 16 kHz mono s16le | Dumped bytes are exactly the decoded PCM the whisper.cpp/vosk backends transcribe (same `decoded` slice passed to `DecodedMicData`); format identity by construction. Offline playback test pending real Vector recording (user step) | met (by construction; field check pending) |
| 4 | Dump errors never crash chipper | `TestAudioDumpBadDirDisablesSilently` PASS: unusable dir → logged warning, dump disabled, no panic, no file handle | met |

### Regression sweep
- `./pkg/wirepod/speechrequest/`, `./pkg/wirepod/assistant/`, `./pkg/wirepod/ttr/` — all ok.
- Pre-existing `endofspeech_test.go` still passes (VAD path untouched).
- Dead `debugWriteFile`/`debugFile` hook fully removed (grep clean); no other
  references existed.

### Notes / caveats
- First Opus packet is dumped from `ReqToSpeechRequest` (filtered bytes) because
  backends consume it via `FirstReq`, never through `GetNextStreamChunk` —
  without this the recording would miss each utterance's onset.
- Full-repo `go build ./...` cannot run in this container (vosk/coqui/whisper.cpp
  need native SDK headers not installed); the changed package and all its
  pure-Go dependents build and test clean, which covers the diff.

### Routing
PASS → proceed to Gate 4 (code review).