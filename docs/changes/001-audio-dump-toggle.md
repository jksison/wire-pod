---
status: approved   # user approved in-conversation ("yes lets do that")
loop_target: null
iteration: 0
budgets: {loop_max: 5, redesign_max: 2}
parent: null
children: []
---

# 001 audio-dump-toggle (proposal)

## Problem / motivation

Pomodoro voice commands fail on the Android APK because Vosk transcribes
"pomodoro start" as "oh wonderful state" (see 2026-12-25 log). Deciding between
"bigger Vosk model" vs "switch APK to whisper.cpp" requires real audio samples
of the user saying the trigger phrases through Vector's mic. The codebase has a
dead debug hook (`debugWriteFile`, hardcoded false, IntentGraph-only, fixed
/tmp path) that cannot serve this purpose.

## Proposed change

- Files and packages touched: `chipper/pkg/wirepod/speechrequest/speechrequest.go` only.
- STT backends / build tags affected: none (capture is upstream of STT selection;
  works with vosk, whisper.cpp, coqui, leopard identically).
- Cross-repo (WirePod) impact: none.
- Robot-facing surface impact: none — env-gated, off by default, no behavior
  change when unset.

## Design

- Env var `WIREPOD_DUMP_AUDIO=<dir>` (or `true` → default dir `./audio-dump`
  relative to chipper's working directory).
- On first captured utterance, create the directory and open one file per
  utterance: `<UTC-timestamp>-<device>.pcm` containing the decoded 16 kHz mono
  PCM exactly as the STT engines receive it (same bytes as `DecodedMicData`, so
  offline replay matches what vosk/whisper.cpp transcribe). (Revised in review
  iteration 1: originally "high-pass-filtered"; raw decoded is the faithful
  reproduction target.)
- Writing happens in `GetNextStreamChunk` as decoded chunks arrive (covers all
  three stream types), flushed at end-of-speech so partial/aborted streams
  still leave a usable file. Errors are logged, never fatal.
- The old `debugWriteFile`/`debugFile` IntentGraph-only hook is removed
  (dead code, superseded).

## Alternatives considered

| Option | Pros | Cons | Verdict |
|---|---|---|---|
| A: env-gated PCM dump in speechrequest (chosen) | one file, all backends, real mic audio, off by default | none significant | chosen |
| B: extend dead debugWriteFile hook | smaller diff | IntentGraph-only, fixed /tmp path, no toggle | rejected |
| C: record via voicedrive harness | no product change | voicedrive has no robot/mic; can't capture real speech | rejected |

## Acceptance criteria (the deliverable)

| # | Criterion | Verified by | Status |
|---|---|---|---|
| 1 | With env unset, zero behavior change; no files written | code review + grep that default path is no-op | met (review) |
| 2 | With `WIREPOD_DUMP_AUDIO=/tmp/ad`, each utterance writes one `.pcm` file of decoded PCM | E2E: run chipper w/ env, send synthetic streaming-intent gRPC or use existing test harness; inspect file | pending |
| 3 | Dumped PCM is 16 kHz mono s16le playable/convertible (ffplay/sox verify) | E2E: `sox f.pc -r 16000 norm` or whisper offline test hears speech | pending |
| 4 | Dump errors never crash chipper (unwritable dir logs and continues) | code review + manual test with bad path | pending |

## Risks & rollback

- Concurrency: one file handle per utterance, closed at end-of-speech; no
  shared mutable state beyond a sync.Once-style init guard.
- Security: writes only to the operator-specified directory; no secrets. Files
  contain user speech — documented as debug-only, recommend deleting after use.
- Rollback: unset the env var; or revert the single-file diff.

## Iteration log

| iter | gate | verdict | findings/routing | delta since last iter |
|---|---|---|---|---|
| 1 | G2 implement | done | — | initial implementation: env-gated PCM dump in speechrequest.go, dead debug hook removed, 5 new unit tests |
| 1 | G3 e2e | PASS | → G4 | build+vet+tests green in Docker; AC ledger in 001-audio-dump-toggle-e2e.md |
| 1 | G4 review | APPROVED | fixed #1 (file-handle leak on stream error), #2 (first-packet filtered vs raw inconsistency) in-place | both findings g2-level, fixed and re-verified same iteration; see -review.md |