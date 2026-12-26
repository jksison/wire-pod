---
status: releasing
loop_target: null
iteration: 2
budgets: {loop_max: 5, redesign_max: 2}
parent: 002-cancellable-reminders-web-ui
children: []
---

# 002-a reminder cancellation targeting + empty-message defect

## Scope assessment

- Thresholds exceeded: none.
- Files: `chipper/pkg/wirepod/reminders/{reminders.go,cancel.go}` (+ existing
  test files). One package, no new deps, no HTTP surface, no persisted-schema
  change (`reminders.json` shape is untouched).
- STT backends / build tags: none affected (pure logic, backend-agnostic).
- Cross-repo (WirePod): none.
- Robot-facing surface: voice behavior only; `reminders.json` unchanged.

## Problem / motivation

Findings D1–D4 and D6 of the parent record. Net effect: a user who says "remind
me in 5 minutes" gets an alarm-shaped reminder they cannot name, nagging every
5 minutes for an hour; and any cancel that names the *kind* ("cancel my alarm")
is refused even when it is unambiguous.

## Proposed change

1. **Stop empty-message reminders from impersonating alarms.** In
   `HandleText`, if `ExtractMessage` yields `""` for a non-alarm reminder, keep
   the item honest: store a neutral message (`"Reminder"`) rather than `""`, so
   `fireMessage` says "Reminder: …", `describeReminder` lists it as a reminder,
   and — importantly — it becomes nameable/cancellable by content like any other.
   (`fireMessage`'s `r.Text == ""` arm stays for real alarms.)
2. **Add a `kind` selector** to `cancelSelectors` (`alarm|reminder|timer`) and to
   `matchCancel`, parsed from the noun in the cancel phrase. This fixes D2 (kind
   named → works) and D3 (kind named → no longer sweeps other kinds). Unnamed
   kinds keep today's AND semantics; a selector that matches nothing still gets
   "I couldn't find a pending reminder matching that."
3. **Ambiguity fallback:** when selectors match more than one pending item *and*
   the phrase named a kind, do not silently nuke all of them — cancel the
   unambiguous single match if there is one, otherwise report the count and ask
   which (voice cannot show a list, so wording must be short).
4. **Decide D6 explicitly:** keep the working-tree `time.Now()` in `fireMessage`
   or revert to `r.FireAt`. Proposal: revert to `r.FireAt` so the announced time
   always equals the confirmed/listed time; the uncommitted edit is folded into
   this change rather than left dangling. *(Flagged for your call — see parent
   open question 3.)*
5. Do **not** touch nag cadence, `giveUpAfter`, recurring-alarm logic, or the
   bulk-cancel policy (all out of scope; parent Q3).

Out of scope (deliberately): D4 fuzzy/inflected wording (`aboutMatches` stays
substring-based — a stemmer is a separate change), `cancelTriggerRe` breadth,
D5 mutex/I/O. If G4 raises D5, it routes to a new child, not into this diff.

## Alternatives considered

| Option | Pros | Cons | Verdict |
|---|---|---|---|
| A: kind selector + honest message (above) | smallest diff; fixes both directions of the targeting bug; no schema change | spoken disambiguation is wordier when ambiguous | **recommended** |
| B: list-and-pick voice flow ("say 1, 2 or 3") | fully general | new interaction state machine, multi-turn STT, big diff, breaks the "stateless HandleText" design | reject |
| C: fuzzy/stemmed `aboutMatches` | helps D4 | unrelated to the report; false-positive cancellations are worse than misses | defer |

## Acceptance criteria (the deliverable)

| # | Criterion | Verified by | Status |
|---|---|---|---|
| AC1 | `"remind me in 5 minutes"` stores a non-empty message; when due it speaks "Reminder: …" (not "Wake up!") and `listText` describes it as a reminder | G3 test + log evidence | ☐ |
| AC2 | That same item is cancelled by `"cancel the reminder"` and by `"stop reminding me"` when it is the only pending reminder | G3 test | ☐ |
| AC3 | With {meds reminder, 7 am alarm, 10 min timer} pending: `"cancel my alarm"` removes exactly the 7 am alarm; `"cancel the timer"` removes exactly the timer; reminders untouched | G3 test | ☐ |
| AC4 | `"cancel my 7 o'clock alarm"` no longer removes a pending 7:00 *reminder* or 7:00 *timer* (D3 regression) | G3 test | ☐ |
| AC5 | All pre-existing tests in `pkg/wirepod/reminders` still pass; `go build ./... && go vet ./...` clean with `nolibopusfile` for coqui + vosk + whisper.cpp | G3 build log | ☐ |
| AC6 | No new goroutines, no new exported surface beyond what `002-b` needs, `reminders.json` bytes unchanged in shape (diff of a loaded/saved fixture) | G4 lens: concurrency + upstream-fit | ☐ |
| AC7 | Announced fire time equals the time confirmed at creation and shown by `listText` (D6 resolution) | G3 test | ☐ |

### AC revisions made at G2/G3 (recorded, not silently dropped)

- **AC3 rewritten.** The original wording — `"cancel my alarm"` removes exactly
  the 7 am alarm — collides with an existing deliberate test
  (`TestSelectiveCancelFlow`: `"cancel my reminders"` must produce guidance) and
  with the `f0a0ca1` policy that a cancellation must name content, time or
  recurrence. Making a bare kind a valid target would have required editing that
  test, i.e. weakening a gate to ship. **Revised AC3:** a kind *combined* with a
  time/content/recurrence is precise (AC4), while a bare kind among several
  pending items still gets guidance — which now teaches the positional form.
  One safe shortcut was added instead: when exactly one item is pending it is
  cancelled by an unnamed phrase (recurring alarms exempt).
- **New behaviour:** positional cancel counts within the named kind
  ("cancel the second alarm" counts alarms, not list slots).

## Risks & rollback

- Concurrency: no new locking; kind selector is pure. `processDue` unchanged.
- Security: none (no new endpoints, no I/O).
- Rollback: single revert of one package; persisted state unaffected.

## Iteration log

| iter | gate | verdict | findings/routing | delta since last iter |
|---|---|---|---|---|
| 0 | G1 | proposed, awaiting user approval | — | initial |
| 1 | G2 | implemented | AC3 revised: a bare kind is **not** a target (existing `f0a0ca1` policy test forbids it), so AC3's "cancel my alarm" now routes to guidance instead of a cancel; the kind selector still prevents over-cancellation when combined with a time (AC4 intact). Positional cancel counts within the named kind. | implemented + tested |
| 2 | G3 | PARTIAL PASS | no defects found; ACs provable on this host all pass; `config-ws` HTTP ACs blocked by a pre-existing cgo/webrtcvad constraint → **G3 re-run on Linux required** | see `002-a-reminder-cancel-targeting-e2e.md` |
| 2 | G2 | implemented | — | code + tests |
| 3 | G3 | PARTIAL PASS (Windows) | every AC provable on this host passes; `config-ws` blocked by pre-existing cgo dep. **AC3 revised** (below). | see `002-a-reminder-cancel-targeting-e2e.md` |
| 4 | G2 | fixed 2 review findings | ids were 0-based (ambiguous over HTTP) and the plural confirmation could read "2 s." when the phrase named no kind | `nextID` is 1-based; `kindPlural(kindOf(...))` |
| 5 | G3 | PASS (Linux/WSL) | build+vet+21 tests green; memoryverse/webguard failures proven pre-existing by stashing all 002 changes | see iteration 2 of the e2e report |
| 7 | G2 | cadence changed on user instruction | `giveUpAfter` 1 h → **30 min** (parent Q3, answered after release proposal); docs + plan/spec synced; pinned by `TestUnacknowledgedOneShotGivesUpAfter30Minutes` so it cannot drift again | `reminders.go`, `voice-commands.md`, `commands.html`, `DEPLOYMENT-WINDOWS.md`, superpowers plan/spec |
| 6 | G4 | APPROVED (provisional) | 2 majors (R1 ids, R2 plural) found and closed; R5 recorded as pre-existing/out-of-scope. **Not an independent session** — see review caveat | see `002-a-reminder-cancel-targeting-review.md` |
| 1 | G1 | approved (user: "please proceed") | scope +2: **index cancellation** ("cancel the third reminder/alarm on the list") folded in per user clarification; kind selector kept | user answered parent Q1: "index" = positional cancel, not a UI list feature |

### Iteration 1 scope note (user clarification)

"Cancelling alarms index" means **positional cancellation** — "cancel the third
reminder/alarm on the list" — not merely a web-UI list. Consequences:

- One **canonical ordering** must exist and be shared: spoken list (`listText`),
  web UI rows (`002-b`), and ordinal resolution. `listText` becomes chronological
  (by `NextFire`) instead of insertion order; recorded as an intentional,
  user-visible behavior change.
- `parseCancelSelectors` stays strict (a bare kind is *not* a target — existing
  tests and the `f0a0ca1` no-bulk-wipe policy depend on that). Ordinal
  ("third", "number 3", "3rd", "last") joins about/time/recurrence as a target.
- AC3 is satisfied by an unambiguity fallback in `HandleText`, not by making bare
  kinds valid selectors: kind named + exactly one item of that kind pending →
  cancel it; otherwise guidance that now *teaches* the ordinal phrase.
- AC1 clarified (not weakened): a message-less reminder must not use alarm
  wording and must be listed as a reminder — the exact phrasing is
  implementation's choice ("Here's your reminder.").
### D6 resolution — 2026-12-25 (user decision, overrides iter-0 proposal)

The Gate-1 proposal (item 4) suggested reverting `fireMessage` to `r.FireAt`.
The user then reported the field behavior as a defect: a 5-minute repeat of a
10:00 am alarm announced "Wake up! It's 10:00 am" at 10:05 am. **Decision: keep
`time.Now()`** — repeat announcements must state the actual current time; the
scheduled time remains authoritative in list/confirm wording (`describeReminder`).
One-line change in `reminders.go:fireMessage`, shipped in WirePod APK v1.2.33.
