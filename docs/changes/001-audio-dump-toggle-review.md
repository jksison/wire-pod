# Review: 001-audio-dump-toggle

## Iteration 1 — verdict: APPROVED (2026-12-25)

### Summary
Single-file, env-gated debug feature (+95/-11 in `speechrequest.go`, plus a new
test file). Off by default with zero behavior change; every failure path logs
and disables rather than crashing. Dead `debugWriteFile` hook removed cleanly.

### Findings
| # | Severity | Lens | file:line | Issue | Suggested fix | Routes to | stuck? |
|---|---|---|---|---|---|---|---|
| 1 | major | concurrency/resource | speechrequest.go GetNextStreamChunk (all 3 stream types) | On `stream.Recv()` error the dump file handle was left open until GC (finishAudioDump only ran at end-of-speech) | call `req.finishAudioDump()` on the error path | g2 | no — **fixed in iteration 1** |
| 2 | minor | consistency | speechrequest.go ReqToSpeechRequest | First-packet dump wrote high-pass-filtered bytes while chunk dumps wrote raw decoded bytes; STT transcribes the raw `DecodedMicData`, so offline replay wouldn't match what the engine heard | dump `decodedFirstReq` (raw) everywhere | g2 | no — **fixed in iteration 1** |
| 3 | nit | clean code | speechrequest.go writeAudioDump | `audioDumpEnabled()` called twice per open (guard + dir fetch) | harmless; mutex makes it cheap and race-free | — | no |

### Routing rationale
Both actionable findings were implementation-level (g2); no design change was
required, so no g1 escalation. Both were fixed within iteration 1 and re-verified.

### Design-drift notes
None. Implementation matches the approved proposal, with one deviation recorded
here: proposal text said "high-pass-filtered PCM"; the code dumps raw decoded
PCM (finding #2 resolution), which is strictly better — it reproduces exactly
what vosk/whisper.cpp transcribe. Proposal doc updated to match.

### AC cross-check
- AC1 (off by default): satisfied — TestAudioDumpDisabledByDefault.
- AC2 (one .pcm per utterance, correct name/content): satisfied — TestAudioDumpWritesPCMFile.
- AC3 (playable 16 kHz mono s16le): satisfied by construction (byte-identical to
  DecodedMicData); field playback pending real Vector recording.
- AC4 (errors never fatal): satisfied — TestAudioDumpBadDirDisablesSilently +
  logging-only error paths (reviewer-verified: no `log.Fatal`/panic in dump code).

### Checks run
- `go build ./pkg/wirepod/speechrequest/` — clean
- `go vet ./pkg/wirepod/speechrequest/` — clean
- `go test ./pkg/wirepod/speechrequest/ ./pkg/wirepod/assistant/ ./pkg/wirepod/ttr/` — all ok (Docker, golang:1.27.4-bookworm + libopus)
- Race detector not run (no `-race` pass in this environment); dump state is
  per-request (`req.dumpFile`) with a mutex only around the shared dir cache —
  reviewer assessment: no shared mutable state introduced on the hot path.