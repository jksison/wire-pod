# Alarms & Reminders Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Voice-driven one-shot alarms/reminders that fire proactively and repeat every 5 minutes until acknowledged.

**Architecture:** New `reminders` package (types, JSON persistence, deterministic time parser, phrase handler, scheduler goroutine) wired into the existing text pipeline via one hook in `ttr.ProcessTextAll`; speaks via the existing `KGSim` plumbing through an injected function variable (avoids import cycle).

**Tech Stack:** Go stdlib only.

**Spec:** `docs/superpowers/specs/2026-12-18-alarms-reminders-design.md`

## Global Constraints

- Minimally invasive; no test bloat (repo PR guidelines) — one focused parser test file, excludable from PR.
- No new web UI, no HTTP endpoints, no exec scripts.
- Constants at top of scheduler file: `repeatInterval = 5 * time.Minute`, `giveUpAfter = 30 * time.Minute`, `tickInterval = 15 * time.Second`.
- Build: `PATH=/Users/johnsison/dev/wire-pod/go/1.27.4-arm64/bin:$PATH GOCACHE=/tmp/gocache-wp`, from `chipper/`.

## Review Focus

- "thanks" said in normal conversation with no pending reminders must NOT be swallowed (normal pipeline continues).
- "at 7" spoken at 15:00 resolves to the NEXT 7:00 (tomorrow), never the past.
- Wire-pod restart with a pending future reminder: re-arms; missed reminders announced once then resume repeating (GiveUpAt refreshed).
- Unparseable time ("remind me atbanana") gets a spoken apology, no silent drop, no crash.
- Robot speaks fire messages even when the creating session ended (ESN stored on the reminder, not the request).

---

### Task 1: reminders core package (types, persistence, parser, handler, scheduler)

**Files:**
- Create: `chipper/pkg/wirepod/reminders/reminders.go` (types, store, CRUD, Speak var, Start scheduler, missed-on-boot)
- Create: `chipper/pkg/wirepod/reminders/parser.go` (`ParseWhen`, phrase matching helpers)
- Test: `chipper/pkg/wirepod/reminders/parser_test.go`
- Modify: `chipper/pkg/vars/vars.go` (add `RemindersPath string = "./reminders.json"` next to `CustomIntentsPath` line 38; add its podDir join next to line 253)

**Interfaces:**
- Produces:
  - `reminders.Speak func(esn, text string) error` (package var; ttr assigns `KGSim`)
  - `reminders.Start()` — idempotent (sync.Once), spawns scheduler goroutine
  - `reminders.HandleText(reqDevice, text string) bool` — true = handled (spoke something), false = pass through
  - `parser.ParseWhen(text string, now time.Time) (time.Time, bool)`
- Consumes: `vars.RemindersPath`, `vars.WriteFileAtomic`

**Parser rules (exact):** lowercase input; "in N minute(s)/min", "in an hour", "in N hour(s)" → now+N; "at H[:MM]" (H 0–23, next future occurrence, i.e. +1 day if already past today); optional "tomorrow" (with time → that day at H:MM; alone → 09:00 next day); strip matched time phrases before extracting reminder message text.

**Steps:**
- [ ] Write failing `parser_test.go` (table: "wake me up at 7" @15:00→next 07:00; "in 20 minutes"; "in an hour"; "remind me tomorrow at 9 to call mom"; "at 7:30pm"…; rejects: "atbanana", no time). Run → FAIL (no package).
- [ ] Implement `parser.go` + `reminders.go`; test → PASS.
- [ ] Add `RemindersPath` var + join in `vars.go`.
- [ ] `go build ./pkg/wirepod/reminders/ ./pkg/vars/` clean; `gofmt` clean.
- [ ] Commit: `feat: reminders core package (persistence, parser, scheduler)`

### Task 2: wire into pipeline

**Files:**
- Modify: `chipper/pkg/wirepod/ttr/matchIntentSend.go` — in `ProcessTextAll` right after `botSerial` is determined: `if reminders.HandleText(botSerial, voiceText) { return true }`; and assign `reminders.Speak = KGSim` in `LoadPlugins` (or package init of ttr).
- Modify: `chipper/pkg/initwirepod/startserver.go` (or `preqs/server.go` New) — call `reminders.Start()` once at boot.

**Interfaces:** consumes Task 1 exports; nothing downstream.

**Steps:**
- [ ] Implement hook + Speak assignment + Start call.
- [ ] `go build ./...` (full chipper) clean; `go vet` on touched packages.
- [ ] Commit: `feat: handle reminder phrases in voice pipeline and start scheduler at boot`

### Task 3: live verification (user-assisted)

- [ ] Restart wire-pod; say "wake me up in 2 minutes" → confirm spoken; wait → fires; say "thanks" after tap → cancelled, "You're welcome!".
- [ ] "remind me to stretch in 1 minute" → fires, repeats at +5min, stops after ack or 30 minutes.
- [ ] Restart mid-pending → re-announced once.
- [ ] "thanks" in normal conversation (no pending) → LLM/normal flow unaffected.