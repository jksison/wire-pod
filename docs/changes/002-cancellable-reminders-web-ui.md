---
status: releasing
loop_target: null
iteration: 2
budgets: {loop_max: 5, redesign_max: 2}
parent: null
children: [002-a, 002-b]
---

# 002 cancel reminders/alarms from the web UI + fix un-cancellable repeats

## Request (as received)

> "I have difficulty cancelling reminders/alarms. Allow me to cancel reminders
> and alarms via the web UI as well as cancelling alarms index. Also the recent
> change in the reminder might have created a new bug where reminders every 5
> minutes have become a new reminder that is not cancellable."

Restated: two things are bundled — (1) a **defect** report about one-shot
reminders that repeat every 5 minutes and appear to be un-cancellable, and
(2) a **feature**: list ("index") and cancel pending reminders/alarms/timers
from the local web UI.

## Scope assessment

- Thresholds exceeded:
  - **Independent concerns (breach):** a bug fix in `pkg/wirepod/reminders`
    targeting logic and a new user-facing web surface ship for different
    reasons, have different risk profiles, and want different version bumps
    (PATCH vs MINOR). Bundling them makes the G4 diff un-reviewable as one unit
    and blocks the pain-relief fix behind UI work.
  - **Robot-facing surface (borderline breach):** the feature adds two new
    `/api/` endpoints *and* touches persisted-state semantics (`reminders.json`
    becomes user-editable through HTTP), which the scoring table counts against
    the request when combined with anything else.
- Not exceeded: files (~5), Go packages (2: `wirepod/reminders`,
  `config-ws`), entrypoints (none), dependencies (none), diff size (if split).
- **Decision: reject as one change, decompose** into two ordered children.

## Decomposition

| slug | what | ships as | depends on |
|---|---|---|---|
| `002-a` | fix reminder cancellation targeting + the empty-message/"becomes an alarm" defect | PATCH | — |
| `002-b` | read-only reminders index + per-item cancel over `/api/`, wired into the web UI | MINOR | none (order is preference only; `a` first removes user pain sooner and makes the UI's descriptions truthful) |

Each child satisfies the thresholds on its own and has its own AC table below.

## Diagnosis summary (evidence: throwaway probes in `pkg/wirepod/reminders`, run
with `go test -tags nolibopusfile -run TestZZ ./pkg/wirepod/reminders/`; probes
deleted, findings reproduced here instead)

### D1 — the reported "new reminder every 5 minutes that I can't cancel" (root cause found)

`ExtractMessage("remind me in 5 minutes")` returns `""` (there are no message
words left after `remindRe` + time stripping). The reminder is then stored with
`Text == ""` and `IsAlarm == false`, and every consumer keys off emptiness:

- `reminders.go:95` `fireMessage` → speaks **"Wake up! It's 9:34 pm."** — alarm
  wording for what the user asked to be a reminder.
- `reminders.go:216` `describeReminder` → lists it as **"alarm at 9:39 pm"**, so
  "what are my reminders?" reports a *different kind of thing* than the one that
  was created. That is the "has become a new reminder" observation.
- `cancel.go:154` `aboutMatches` returns `false` whenever the stored text is
  empty → it can **never** be cancelled by content, only by quoting its fire
  time to the minute.
- Meanwhile `processDue` re-arms it every `repeatInterval` (5 min,
  `reminders.go:17`) until `giveUpAfter` (1 h, `reminders.go:18`) — measured
  **14 announcements over 70 simulated minutes**. So the user hears an alarm
  every 5 minutes for an hour and every natural cancel phrase is refused:

```
"cancel that reminder"   left=1  Tell me which one to cancel, ...
"cancel the reminder"    left=1  Tell me which one to cancel, ...
"stop reminding me"      left=1  Tell me which one to cancel, ...
"cancel my alarm"        left=1  Tell me which one to cancel, ...
```

The `giveUpAfter` 30 min → 1 h change (`d3cce70`) did not create the defect, it
**doubled the exposure window** (6 nags → 12), which is why it surfaced "recently".

### D2 — cancellation has no *kind* selector, so unambiguous phrases are refused

`cancelSelectors` (`cancel.go:12-17`) only carries `about`, `hour/minute`,
`recur`. Naming the kind is not a selector, and `parseCancelSelectors` needs
either " about " or a clock phrase. With four pending items:

```
"cancel my alarm"    left=4  Tell me which one to cancel, ...
"cancel the timer"   left=4  Tell me which one to cancel, ...
"cancel my reminder" left=4  Tell me which one to cancel, ...
```

...even though "alarm", "timer" and "reminder" each name a distinct kind. This
is the bulk of "I have difficulty cancelling reminders/alarms".

### D3 — the converse defect: time-only selectors ignore kind (over-cancellation)

`matchCancel` (`reminders.go:225`) applies hour/minute to *any* kind, so
"cancel my 7 o'clock alarm" also removes a 7:00 reminder, a 7:00 timer and a
recurring 7 am alarm. D2 and D3 are the same missing selector, in both
directions.

### D4 — near-miss wording fails silently-ish

Stored `"call mom"` vs spoken "cancel the reminder about **calling** mom" → no
match (`aboutMatches` reverse containment can't bridge an inflection);
"cancel the **medication** reminder" vs stored "take my meds" → no match.
Also `cancelTriggerRe` swallows any utterance containing
`cancel|delete|remove` even when it was never about a reminder
("remove the shelf" → reminder guidance, never reaches the intent graph).

### D5 — I/O under the scheduler mutex (design, not cosmetic)

`processDue` holds `mu` across `speak()` (`reminders.go:156`), which calls into
`KGSim` → robot websocket. A slow or blocked speak stalls every voice cancel,
every `listText`, and the boot announcement loop for all pending items. Any web
UI list/cancel endpoint added by `002-b` would inherit that stall.

### D6 — uncommitted local edit under review

Working tree has an unreviewed change at `reminders.go:95`:
`fireMessage` now formats `time.Now()` instead of `r.FireAt`. For a nagging
repeat this arguably reads better, but it makes the announced time disagree with
both the confirmation just spoken at creation and `describeReminder`'s listing,
and it is not covered by any test. `002-a` decides its fate explicitly rather
than leaving it dangling.

## Not a defect (checked, to save the next gate time)

- No duplicate creation: 200× concurrent `HandleText` + `processDue` stress left
  the store consistent; `addLocked`/`nextID` and the `kept := reminders[:0]`
  in-place prune are correct.
- `ProcessTextAll` is called once per **final** transcript, so partial-result
  re-transcription cannot create repeat reminders.
- Existing suite passes: `go test -tags nolibopusfile ./pkg/wirepod/reminders/`
  → ok (4 files, all green) before and after the probes.

## Open questions for the user (answer at approval)

1. **"cancelling alarms index"** — read as *"an index/list of alarms I can cancel
   from"*, i.e. a Reminders section in the web UI listing every pending item
   with a Cancel button. If you meant something else (e.g. removing the alarms
   *file*), say so before G2 starts on `002-b`.
2. **Cancel-all** — `f0a0ca1` deliberately deleted bulk-cancel code paths. Do
   you want an explicit "Cancel all" button in the web UI (confirm dialog,
   owner-only, local LAN)? It would reintroduce a bulk path on purpose, in a
   context where the user clicked it. Default in `002-b`: **per-item only**.
3. **Scope of the nag** — should an unacknowledged one-shot still repeat at all
   (`002-a` keeps current 5 min/1 h behavior and only fixes targeting)? Changing
   the cadence is a behavior change I'd rather you decide than infer.

## Iteration log

| iter | gate | verdict | findings/routing | delta since last iter |
|---|---|---|---|---|
| 0 | G1 | decomposed → 002-a, 002-b | scope: independent concerns + robot-facing surface | initial diagnosis D1–D6 |
| 1 | G1 | user answered Q1 (index = positional cancel) and Q2 (bulk button yes), said proceed | Q3 unanswered → nag cadence left as-is in `002-a` | children approved, G2 starting |
| 2 | G2/G3 | both children implemented and verified on Linux | 2 defects found by review and fixed (0-based ids, "2 s." plural) | see child records |