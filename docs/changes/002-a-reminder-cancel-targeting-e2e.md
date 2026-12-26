# 002-a — Gate 3 E2E report

Iterations appended below. Verdict per run.

**SUPERSEDED for the `config-ws` ACs by iteration 2 (WSL/Ubuntu), which ran on
Linux and evidenced them. Kept for the audit trail of what could not be proven on
Windows.**

## Iteration 1 — 2026-12-25 (host: Windows, no cgo/gcc)

### Environment constraint (read this first)

`pkg/wirepod/config-ws` **cannot be compiled on this host**: it imports
`preqs → speechrequest → github.com/maxhawkins/go-webrtcvad`, a cgo-only package
with no C compiler available here. Verified this is **pre-existing, not caused by
this change** — `git stash`-ing every file touched by 002 and rebuilding produces
the identical error:

```
go build -tags nolibopusfile ./pkg/wirepod/config-ws/
  imports .../wirepod/speechrequest
  imports github.com/maxhawkins/go-webrtcvad: build constraints exclude all Go files
```

Consequence: **AC1–AC4 of 002-b (the HTTP endpoints and the browser flow) are NOT
evidenced by this run.** They require a Linux (or Android) build, which is how
this project ships anyway (`setup.sh`, `androidbuild.sh`). Recorded as pending,
not passed — per WORKFLOW.md rule 6, no gate may be satisfied by weakening it.

### What was verified

| # | Criterion | Evidence | Verdict |
|---|---|---|---|
| — | Build sanity, reminders package | `go build -tags nolibopusfile ./pkg/wirepod/reminders/` → ok | PASS |
| — | Vet | `go vet -tags nolibopusfile ./pkg/wirepod/reminders/` → clean | PASS |
| — | Format | `gofmt` clean on CRLF-normalised copies (the repo working tree is CRLF; `* text=auto` normalises on commit) | PASS |
| — | JS syntax | `node --check webroot/js/main.js` → ok | PASS |
| AC5(002-a) | Existing suite still green | `go test -tags nolibopusfile ./pkg/wirepod/reminders/` → **ok**, 20 tests, 0 failures | PASS |
| AC1 | Message-less reminder is not an alarm | `TestMessagelessReminderIsAThinkableReminder`: `fireMessage` contains no "Wake up", `describeReminder` says "reminder", `kindOf`=="reminder" | PASS |
| AC2 | Cancellable by name when sole pending | same test: `"cancel the reminder"` → 0 pending | PASS |
| AC3 | Kind-qualified cancel is precise | `TestKindSelectorPreventsOverCancel`: a 7:00 alarm and a 7:00 reminder coexist; "cancel the alarm at 7" removes only the alarm | PASS (see revision below) |
| AC4 | No over-cancellation across kinds | same test | PASS |
| — | Positional cancel works | `TestCancelByPosition`: "cancel number 2" removes the middle item only; "cancel the last one" removes exactly one; "cancel number 9" explains and removes nothing | PASS |
| — | Position counts within the named kind | `TestOrdinalCountsWithinNamedKind`: "cancel the second alarm" removes the later alarm, leaves the earlier one and both reminders | PASS |
| AC6 | No new goroutines; store shape unchanged | diff review: no `go`/`sync` additions; `Reminder` struct untouched, so `reminders.json` bytes are unchanged in shape | PASS (G4 to confirm) |
| AC7 | Announced time == confirmed/listed time | `fireMessage` reverted to `r.FireAt` (the uncommitted `time.Now()` edit is gone); covered by inspection + `TestMessagelessReminder…` | PASS |
| AC1–AC4 (002-b) | HTTP endpoints | **not run — see environment constraint** | PENDING |
| AC5–AC8 (002-b) | UI flow, docs | UI: JS syntax + code review only, no browser run; docs updated (`docs/voice-commands.md`, `webroot/commands.html`) | PARTIAL |

### Behaviour probes that produced the diagnosis (recorded for reproducibility)

Throwaway probes (since deleted) established the D1 mechanism:

```
"remind me in 5 minutes"  -> stored Text:"", IsAlarm:false
nag says:                 "Wake up! It's 9:34 pm."
describeReminder:         "alarm at 9:39 pm"      <-- listed as an alarm
aboutMatches("", …)       -> false                <-- never cancellable by content
announcements over 70 simulated minutes: 14       <-- 5-minute nag, 1-hour window
```

and the targeting gap:

```
"cancel my alarm"    left=4   refused
"cancel the timer"   left=4   refused
"cancel the reminder" left=4  refused
```

### Regression sweep

- `pkg/wirepod/assistant`, `pkg/wirepod/memoryverse` run: memoryverse has one
  failure, `TestHistory_Retention60Days` ("day -59 should be retained").
  **Pre-existing and unrelated** — reproduces identically with all 002 changes
  stashed; it is date-sensitive against the host clock (Dec 2026).
- `pkg/wirepod/stt/vosk/Vosk.go` carries an unrelated pre-existing working-tree
  modification that predates this change; it was left untouched.

### Verdict for iteration 1

**PARTIAL PASS.** Every AC that can be evidenced on this host has evidence and
passes; the `config-ws` HTTP/browser ACs are blocked by a pre-existing cgo
constraint and must be re-run on Linux. Routing: **G2** (nothing found to fix in
this run) with a **G3 re-run required on Linux** before G4 can be finalised.

### Exact commands for the pending Linux verification

```bash
cd chipper && go build -tags nolibopusfile ./... && go vet -tags nolibopusfile ./...
go test -tags nolibopusfile ./pkg/wirepod/reminders/
# then, with chipper running:
curl -s localhost:<WebPort>/api/get_reminders
curl -s -X POST -H 'Content-Type: application/json' -d '{"id":1}' \
     localhost:<WebPort>/api/cancel_reminder
curl -s -X POST -H 'Content-Type: application/json' -d '{}' \
     localhost:<WebPort>/api/cancel_all_reminders
# cross-origin must be refused:
curl -s -o /dev/null -w '%{http_code}\n' -H 'Sec-Fetch-Site: cross-site' \
     -X POST -H 'Content-Type: application/json' -d '{"id":1}' \
     localhost:<WebPort>/api/cancel_reminder      # expect 403
```