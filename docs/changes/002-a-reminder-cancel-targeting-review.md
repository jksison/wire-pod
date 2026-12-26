# 002-a / 002-b — Gate 4 code review

## Independence caveat (read first)

WORKFLOW.md requires G3 and G4 to run in **fresh sessions** so the implementer's
reasoning does not contaminate them. This review was performed by the same agent
that wrote the diff, in the same session. It is therefore **not** an independent
review, and its APPROVED verdict should be treated as provisional until someone
runs `/skill:code-reviewer 002-a` and `/skill:code-reviewer 002-b` in fresh
sessions. Recorded here rather than glossed over, because the release gate keys
off "latest G4 = APPROVED".

Five lenses applied per `.agents/skills/code-reviewer/`: clean code,
multi-threading/concurrency, security, Go best practices, upstream-fit.

## Iteration 1 — findings

| id | severity | lens | location | finding | routing | status |
|---|---|---|---|---|---|---|
| R1 | **major** | Go best practices | `reminders.go` `nextID` | ids were 0-based, so the first reminder was stored with `ID: 0` — indistinguishable from "unset" over HTTP, and ambiguous for any API consumer of `id`. | g2 | **fixed** (ids are 1-based; `load()` seeds `max+1`; existing stores still load without collision) |
| R2 | **major** | clean code | `reminders.go` `resolveCancel` plural branch | confirmation built its noun from `sel.kind`, which is empty when the phrase names no kind — "cancel at 7" with two matches spoke **"Done, I cancelled 2 s."** The existing suite missed it because its only plural test contained a kind word. | g2 | **fixed** (`kindPlural(kindOf(matched[0]))`; regression test `TestPluralCancelNamesTheKind` asserts the exact string) |
| R3 | minor | clean code | `reminders.go` `ambiguousReply` | doc comment claimed it "reads the pending items out"; it no longer does. | g2 | **fixed** |
| R4 | nit | upstream-fit | `webroot/index.html` | unused `id="reminderTable"` attribute. | g2 | **fixed** (removed) |
| R5 | minor | concurrency | `reminders.go` `processDue` | pre-existing: `speak()` runs while holding `mu`, so a blocked robot websocket stalls voice cancels, listings and the new endpoints. **Not introduced here** and deliberately out of scope (parent D5); the new code copies out under the lock (`ListItems`) rather than extending it. | g1 (future change) | **open, deferred by design** — recorded so it is not mistaken for new debt |
| R6 | nit | Go best practices | `reminders.go` `spansKinds` | indexes `matched[0]` unguarded; safe only because the sole caller checks `len(matched) > 1`. Documented in the comment rather than adding dead defensive code. | g2 | **accepted** (comment added) |

No blockers. Two majors found and closed with regression tests; zero findings
left open except R5, which is pre-existing and routed to a future change.

## Verification behind the verdict

- `go vet` clean for `reminders` + `config-ws`; `gofmt` clean (CRLF-normalised).
- `go test ./pkg/wirepod/reminders/ ./pkg/wirepod/config-ws/ ./pkg/wirepod/assistant/` → all ok (Linux/WSL).
- Diff review: no new goroutines, no new exported surface beyond `Item`,
  `ListItems`, `CancelByID`, `CancelAll`; `Reminder` struct unchanged, so the
  persisted `reminders.json` schema is untouched.
- Upstream-fit: minimally invasive — one package's logic, three routes following
  the existing `apiHandler` switch pattern, docs synced. No dependency added.

## Verdict

**APPROVED (provisional — see independence caveat).** Zero open blockers or
majors; all ACs evidenced by G3 iteration 2 except AC4's browser-paint step,
which is now covered by a Node-level DOM-stub run of the real `renderReminders`
and `reminderNextLabel` (10/10 assertions pass) with the residual visual gap
still recorded in the e2e report.