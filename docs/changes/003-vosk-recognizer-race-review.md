# 003 — vosk recognizer allocation race — Gate 4 code review record

## Iteration 1 — verdict: CHANGES REQUESTED (2026-12-25)

Reviewer: independent Gate 4 agent (fresh session; no part in design,
implementation, or testing). Scope reviewed: uncommitted diff to
`chipper/pkg/wirepod/stt/vosk/Vosk.go` plus full-file scan of the whole
`wirepod_vosk` package (`Vosk.go`, `context.go`) per AC2.

### Summary

The core fix is sound: `getRec()` now holds `recsmu` end-to-end (snapshotting
`model` under the lock), `Init()` serializes the free/swap/append critical
section, and the new `releaseRec()` helper bounds-checks releases under the
lock. The full-file lock-discipline scan (AC2) passes — every access to
`model`, `gpRecs`, `grmRecs`, `modelLoaded` and every recognizer create/free
occurs under `recsmu`, and there are no nested-lock/deadlock paths. However,
one approved-design element was not implemented: proposal item 4 requires
`STT()` to guard `getRec`'s `(nil, -1)` result and return an error, but
`STT()` dereferences the result unconditionally (blocker R1). Verdict:
CHANGES REQUESTED, routed to G2 (implementation defect against an approved
design — no redesign needed).

### Findings

| # | Severity | Lens | file:line | Issue | Suggested fix | Routes to | stuck? |
|---|----------|------|-----------|-------|---------------|-----------|--------|
| R1 | **blocker** | concurrency / Go best practices | `chipper/pkg/wirepod/stt/vosk/Vosk.go:239-240` | `STT()` does `rec, recind := getRec(withGrm)` then immediately `rec.SetWords(1)` with **no nil check**. When `getRec` returns `(nil, -1)` (model not loaded yet, or recognizer creation failed — the exact failure modes this change introduces graceful handling for), this is a nil-pointer dereference / cgo call on a nil recognizer → panic or segfault, i.e. the same crash class the change exists to eliminate. This contradicts approved proposal item 4 ("`STT` returns an error (which preqs already treats as a non-fatal per-request failure)"); `runTest` guards the same contract (Vosk.go:124-127) but `STT` does not. | After `getRec`, add `if rec == nil { return "", errors.New("vosk: no recognizer available") }`. The consumer already handles it: `pkg/wirepod/preqs/intent.go:34-42` logs and continues on a per-request STT error. | **g2** | no |
| R2 | minor | concurrency / clean code | `chipper/pkg/wirepod/stt/vosk/Vosk.go:86` (+ `context.go:23`) | `GetGrammerList()` runs **while holding `recsmu`**: it iterates every intent keyphrase, all localization strings, custom intents, and numbers, calling `model.FindWord` per word. On a grammar-mode reload this blocks every concurrent speech request for the duration, against the proposal's stated principle that expensive work stays before the lock. Impact limited to opt-in grammar mode (`VOSK_WITH_GRAMMER`). | Pass `aModel` explicitly (or snapshot it) and call `GetGrammerList` before `recsmu.Lock()`; requires a one-line signature change in `context.go`. If the maintainer considers touching `context.go` outside this change's one-file scope, that becomes a design/scope question → escalate g1. | g2 | no |
| R3 | minor | concurrency | `chipper/pkg/wirepod/stt/vosk/Vosk.go:68-82` (Init free loop), `:214-227` (releaseRec) | Residual reload-path hazard (pre-existing, not introduced by this diff): `Init()` frees recognizers that may still be **InUse** by in-flight requests (use-after-free for those holders), and a stale holder's later `releaseRec(withGrm, oldInd)` can mark a *newly created* recognizer idle while another goroutine holds it → two goroutines on one recognizer. **Severity justification (per WORKFLOW.md rule 6):** filed minor, not major, because (a) the hazard exists identically in the pre-change code (worse there: unlocked frees and an unbounded `gpRecs[recind]` write that could panic after a slice reset), so this diff is strictly safer; (b) model reload mid-flight is rare (STT service reload path, `preqs/server.go:68`); (c) the proposal explicitly scopes out "any restructuring of the recognizer pool" and was approved on that basis. | Optional hardening only: skip freeing InUse recognizers / generation-tagged releases. Any real fix needs in-flight tracking or a drain mechanism = recognizer-pool restructuring = **design change**; if pursued, route g1. Not required to close this iteration. | g2 (escalate g1 if a real fix is wanted) | no |
| R4 | nit | concurrency | `chipper/pkg/wirepod/stt/vosk/Vosk.go:252` | Pre-existing (outside the diff): the non-EOF stream-error path `return "", err` inside the STT chunk loop exits without `releaseRec`, so that recognizer stays `InUse = true` forever; repeated errors grow the pool unboundedly. Now trivially fixable with `defer releaseRec(...)` style cleanup. | Do **not** fix in this change — per AGENTS.md minimal-invasiveness and the rework rule ("fix only what was found"), bundling this expands the diff. Recorded for a follow-up change if desired. | g2 (defer/optional) | no |
| R5 | nit | clean code / upstream fit | `chipper/pkg/wirepod/stt/vosk/Vosk.go:152-163` | The `getRec` doc comment is ~13 lines of concurrency narrative. The content explains *why* (acceptable), but AGENTS.md says "no filling code with … comments"; upstream style is terser. Inline comments at :168, :184-185, :203 are fine. | Trim the doc block to 2–3 lines (the crash rationale can live in the change record, which already has it). Optional. | g2 (optional) | no |

No downgrades of any pre-existing severity were made; R3's minor rating is a
first-time severity assignment with the written justification above.

### Routing rationale

- **R1 → g2**: the routing table sends blockers to g1 only when they *invalidate
  the approved design*. Here the design is correct and already prescribes the
  fix (proposal item 4); the implementation simply missed it. This is an
  implementation defect → G2 fix-forward.
- **R2 → g2**: local fix within the change's spirit; flagged g1 only if the
  `context.go` signature change is judged out of scope.
- **R3 → g2 (with g1 escalation note)**: as-shipped code matches the approved,
  scope-limited design; anything more is a design question.
- **R4/R5 → g2, explicitly optional/deferred** to avoid drive-by diff growth
  during rework (WORKFLOW.md Gate 2 rework rule).

Earliest required gate: **G2**. Loop restarts at G2 for R1 (and optionally
R2/R5); G3 re-run, then G4 re-review.

### Design-drift notes (implementation vs approved proposal)

1. **Drift — R1**: proposal item 4 requires both callers to guard `(nil, -1)`;
   only `runTest` does. `STT` was left unguarded.
2. **Partial tension — R2**: proposal principle "the expensive `NewModel()`
   load stays before the lock" is honored for `NewModel`, but `GetGrammerList`
   (also expensive, grammar-mode only) ended up inside the critical section.
   Not called out in the proposal either way; minor.
3. Everything else matches the proposal: single-mutex approach (option A),
   `releaseRec` helper with bounds check, nil guard on `model.Free()`,
   `log.Fatal` → `(nil, -1)` in `getRec`, unlock-before-`log.Fatal` in `Init`
   (Vosk.go:93, :100 — verified correct; the mutex is released before the
   process dies, though note `log.Fatal` makes the subsequent `return err` at
   :64-65 dead code — pre-existing pattern, harmless).

### AC2 conclusion (full-file lock-discipline scan — reviewer's deliverable)

Scanned `Vosk.go` (all functions: `Init`, `runTest`, `getRec`, `releaseRec`,
`STT`) and `context.go` (`GetGrammerList`):

- **`model`** — written/freed only under `recsmu` (`Init`, Vosk.go:68-105,
  incl. the new nil guard at :80-82); read via lock-held snapshot in `getRec`
  (:186-190); `context.go:23` `GetGrammerList` reads the global but is only
  ever called from `Init` at :86 **inside** the locked region (verified sole
  call site by grep). ✅
- **`gpRecs` / `grmRecs`** — every read/write confined to `Init` (:69-105,
  locked), `getRec` (:165-166 lock/defer-unlock covers both scan and append),
  and `releaseRec` (:218-219 locked, bounds-checked). No other access in the
  package. ✅
- **`modelLoaded`** — read and written only in `Init` under the lock (:69,
  :104). ✅
- **Recognizer create/free** — creation: `Init` (:92, :98, locked) and
  `getRec` (:195/:197, locked); free: only the `Init` teardown loops (:71-78,
  locked). No create/free outside the lock anywhere. ✅
- **Deadlock/lock-ordering** — no code path calls a locking function while
  holding `recsmu`: `getRec` calls only vosk C APIs; `Init` releases at :105
  *before* invoking `runTest()` (:109), so `runTest → getRec` locks cleanly;
  `GetGrammerList` takes no locks. Single mutex, no ordering concerns. ✅
- **`log.Fatal` inside locked sections** — both new ones (`:93-94`,
  `:100-101`) unlock first; process termination makes the held-mutex question
  moot, and the pattern is not misleading. ✅
- Note (not an AC2 violation): `releaseRec` reads `GrammerEnable` before
  taking the lock (:220); `GrammerEnable` is only written once at startup
  (:43) before any goroutine runs — benign, pre-existing pattern.

**AC2 verdict: PASS.**

### AC ledger (Gate 4 view)

| AC | Status at this iteration |
|----|--------------------------|
| AC1 | Evidence stands — G3 build-sanity PASS; independently re-verified this session: `go vet` + `go build -tags nolibopusfile ./pkg/wirepod/stt/vosk/` via WSL → EXIT=0 |
| AC2 | **PASS** — concluded above (full-file scan) |
| AC3 | Evidence stands — G3 device E2E PASS (no re-test needed for R1; fix is a guard, re-verified at G3 re-run per loop rules) |
| AC4 | Evidence stands — G3 regression sweep PASS |
| AC5 | **NOT MET this iteration** — one blocker open (R1) → verdict CHANGES REQUESTED |

### Checks run

- Full read of `Vosk.go` (complete final file, not just hunks) and `context.go`.
- `git diff` review of the change under review.
- Independent `go vet` + `go build` with tag `nolibopusfile` and the arm64
  CGO include path (WSL Ubuntu-24.04): EXIT=0, no diagnostics.
- Grep sweeps: sole call site of `GetGrammerList`; STT error handling in
  `pkg/wirepod/preqs` (intent.go:34-42 confirms per-request errors are
  non-fatal, validating the R1 fix shape); package file list.
- Race detector **not** run by the reviewer (no robot-connected host in this
  session); runtime race evidence rests on G3's device soak (AC3), which
  exercises the changed path via `stttest.pcm` transcription on every cold
  start.

### Final verdict

**CHANGES REQUESTED** — 1 blocker (R1, route g2), 2 minor, 2 nit. AC2 PASSes;
AC5 fails until R1 is fixed and re-verified. Loop restarts at Gate 2.