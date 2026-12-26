---
status: releasing
loop_target: null
iteration: 2
budgets: {loop_max: 5, redesign_max: 2}
parent: null
children: []
---

# 003 — Fix vosk recognizer allocation race (startup SIGSEGV crash loop)

## Scope assessment

- Thresholds exceeded: **none**.
- Files: `chipper/pkg/wirepod/stt/vosk/Vosk.go` only (1 file, 1 package).
- STT backends / build tags: vosk backend only; no tag changes (`nolibopusfile`
  unaffected); no new dependencies; CGO env unchanged.
- Cross-repo (WirePod): none — packaging picks the fix up via the normal
  `WIREPOD_ROOT` build.
- Robot-facing surface: none (no ports, protocol, persisted state, or config
  schema changes). `reminders.json` and `apiConfig.json` untouched.

## Problem / motivation

Field report (Galaxy S9 / SM-G960W, Android 10): after installing a new build,
the app entered a crash loop at startup. `logcat -b crash` showed repeated
`SIGSEGV (SEGV_MAPERR)` with the backtrace entirely inside `libvosk.so`:

```
fst::ComposeFstMatcher::FindNext / DeleteStates
kaldi::LatticeIncrementalDecoderTpl::Decode / GetLattice
Recognizer::UpdateGrammarFst
fst::Fst::Read
_cgo_...Cfunc_showFileOpen (libWirePod.so)
```

`libvosk.so` was verified byte-identical (md5) to the previously shipped build,
so the crash is not a library regression. Root cause in `Vosk.go`:

`getRec()` used `defer recsmu.Unlock()` but then **manually called
`recsmu.Unlock()` mid-function** and created recognizers (`vosk.NewRecognizer`)
**outside the lock**, on the shared `model` pointer. Two concurrent
speech-request goroutines (or a request overlapping an `Init()` reload) could
both enter recognizer creation against the same model. vosk/kaldi FST
composition is not thread-safe for concurrent use of a shared model, producing
the segfault above. Secondary defects in the same area:

- `Init()` mutated `model`, `gpRecs`, `grmRecs`, `modelLoaded` with **no lock
  held**, so a model reload could interleave with in-flight `getRec`.
- The recognizer-release blocks in `runTest()`/`STT()` indexed
  `grmRecs[recind]`/`gpRecs[recind]` **without the lock** while the slice could
  be appended to concurrently.
- `log.Fatal` on recognizer-creation failure took down the process even though
  the surrounding design (preqs/server.go) treats STT failure as non-fatal.

## Proposed change

All in `Vosk.go`, minimally invasive:

1. **`getRec()`**: hold `recsmu` for the whole operation (reuse + allocate);
   snapshot the `model` pointer under the lock; return `(nil, -1)` instead of
   `log.Fatal` when the model is not loaded or creation fails. Recognizer
   creation is fast; holding the lock end-to-end removes the race window
   entirely (chosen over a separate `creationMu` + double-checked locking, which
   adds a second lock to reason about for no measurable gain).
2. **`releaseRec(withGrm, ind)`** (new small helper): mark a recognizer idle
   under `recsmu`, with a bounds check; used by both `runTest()` and `STT()`.
3. **`Init()`**: perform the free-old-model / swap-in-new / append-initial-
   recognizers sequence under `recsmu`. The expensive `NewModel()` load stays
   **before** the lock so a reload never stalls speech requests; only the
   critical section is serialized. `model.Free()` gets a nil guard.
4. **Callers** (`runTest`, `STT`): guard `getRec`'s `(nil, -1)` result —
   `runTest` skips with a log line; `STT` returns an error (which preqs already
   treats as a non-fatal per-request failure).

Out of scope (deliberately): vosk upstream/kaldi thread-safety beyond our call
sites, grammar-mode features (`VOSK_WITH_GRAMMER`), the reminder subsystem
(separate concern — its one-line time fix is recorded under 002-a's D6
resolution), and any restructuring of the recognizer pool.

## Alternatives considered

| Option | Pros | Cons | Verdict |
|---|---|---|---|
| A. Hold `recsmu` across getRec + lock Init's swap (chosen) | Removes every race window with one mutex; smallest diff; easiest to review | Serializes recognizer creation (fast, sub-ms) | **Recommended** |
| B. Separate creation mutex + double-checked locking | Creation not serialized | Two locks, subtler invariants, bigger review surface | Rejected |
| C. Per-request recognizers, never pooled | No shared state | Recreates the model-side FST per request; slow on S9-class hardware | Rejected |

## Acceptance criteria (the deliverable)

| # | AC | Verified by |
|---|---|---|
| AC1 | `go vet ./pkg/wirepod/stt/vosk/` clean, and the arm64 Android cross-build (`WirePod/android/build.sh`) succeeds end-to-end with the fix (EXIT=0, bundled-native-lib verification passes) | G3 build-sanity run |
| AC2 | Lock discipline: every read/write of `model`, `gpRecs`, `grmRecs`, `modelLoaded`, and every recognizer create/free happens while holding `recsmu`; no code path creates or releases a recognizer outside the lock | G4 reviewer, full-file scan |
| AC3 | Runtime stability: on the test device (SM-G960W), cold start logs "VOSK initiated successfully" and "Vosk test successful!", process stays alive through a ≥60s soak and repeated restarts, and `logcat -b crash` contains **zero** wirepod SIGSEGV entries during the run | G3 device E2E |
| AC4 | Regression: voice recognition reports ready; reminders scheduler starts and processes pending reminders normally; web UI (8080), chipper port 8084, and mDNS/Vector discovery unaffected | G3 device E2E + regression sweep |
| AC5 | G4 review verdict APPROVED with zero blockers/majors | G4 artifact |

## Risks & rollback

- Risk: holding `recsmu` during `NewRecognizer` briefly serializes concurrent
  first-utterance recognizer allocation. Creation is sub-ms; pooled reuse is
  the common path. Accepted.
- Risk: `Init()` holds the lock while creating two recognizers (~1s on S9).
  Speech requests arriving mid-reload wait instead of crashing. Strictly better
  than the status quo.
- Rollback: single-file revert; no persisted-state or protocol impact.

## Iteration log

| iter | gate | verdict | findings/routing | delta since last iter |
|---|---|---|---|---|
| 0 | G1 | proposed | — | initial |
| 1 | G1 | approved (user directive: "can you fix this bug", then "complete this fix with the application architect through the workflow" — implementation pre-dates this record by user request; recorded honestly per WORKFLOW.md resumption rules) | — | proposal + ACs written; status in_progress |
| 1 | G2 | implemented (pre-recorded, user-directed) | self-check: `go vet ./pkg/wirepod/stt/vosk/` exit 0 (WSL Ubuntu-24.04, CGO_CFLAGS→built-libs includes); APK v1.2.34 built EXIT=0 | implemented `Vosk.go` fixes 1–4 above |
| 1 | G3 | PASS | F-1 informational: device had v1.2.35 (external rebuild, same Vosk.go) not v1.2.34; ACs unaffected | see `-e2e.md` iteration 1 |
| 1 | G4 | CHANGES REQUESTED | R1 blocker→g2 (STT missing nil guard); R2/R3 minor, R4/R5 nit deferred per rework rule; AC2 PASS | see `-review.md` iteration 1 |
| 2 | G2 | fixed: R1 | added `if rec == nil` guard in `STT()` returning an error (R2–R5 intentionally not touched — rework rule) | one-hunk diff in `Vosk.go`; committed as `2fa6b3f` |
| 2 | G3 | PASS (re-run on v1.2.37) | F-3/F-4 informational (stale task premise: committed tree + device on v1.2.37); AC1/AC3/AC4 re-evidenced, 0 crashes, 71s soak, live voice command processed | see `-e2e.md` iteration 2 |
| 2 | G4 | APPROVED | R1 CLOSED (`Vosk.go:240-242`), 0 new findings; AC2 re-confirmed; AC5 MET | see `-review.md` iteration 2 |
| 2 | G5 | release proposed — awaiting user tag approval | PATCH bump: wire-pod `v1.2.36`, WirePod `v1.2.37` (paired; APK lineage consumed 1.2.36 as untagged intermediate) | artifact `WirePod-1.2.37.apk` sha256:2ed189cf0c2d057f… 101,139,423 bytes, installed + verified on SM-G960W |

## Gate 5 — release proposal (awaiting approval)

- **Deliverable check:** G3 latest = PASS (iteration 2), G4 latest = APPROVED
  (iteration 2), AC1–AC5 all evidenced, no `stuck` findings, budgets respected
  (2 of 5 loop iterations, 0 redesigns).
- **SemVer rationale:** bug fix only, no API/config/persisted-state change →
  **PATCH** (SemVer 2.0.0 §9: "PATCH version must be incremented when you
  backwards compatible bug fixes"; project convention table: "Bug fix … PATCH").
- **Versions:** wire-pod `v1.2.36` (fix commits `2fa6b3f`, `799337c` since
  `v1.2.35`); WirePod `v1.2.37` (APK lineage: 1.2.36 was an untagged
  intermediate build containing the vosk fix but not the reminders re-apply).
  Pairing: WirePod v1.2.37 embeds wire-pod @ ≥ `799337c` via `replace`.
- **Artifacts:** `WirePod/android/WirePod-1.2.37.apk`, sha256
  `2ed189cf0c2d057f…`, 101,139,423 bytes; built via `android/build.sh v1.2.37`
  (EXIT=0, native-lib verification OK); installed and verified running on
  SM-G960W (v1.2.37, 0 crash-buffer entries).
- **CI plan:** tagging WirePod `v*` triggers `.github/workflows/release.yml`
  (macOS DMG + Windows installer) on the fork; wire-pod tag triggers
  `docker-publish.yml` if a GitHub release is created. Android APK is local
  (`android/build.sh`) per existing practice — no CI change needed.
- **Proposed tag commands (run ONLY on user approval):**
  ```sh
  git -C wire-pod tag -a v1.2.36 -m "vosk recognizer race fix + reminder repeat-time fix" && git -C wire-pod push origin v1.2.36
  git -C WirePod tag -a v1.2.37 -m "pairs with wire-pod v1.2.36" && git -C WirePod fork push fork v1.2.37
  ```