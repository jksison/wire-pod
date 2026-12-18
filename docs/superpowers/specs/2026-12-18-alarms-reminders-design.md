# Alarms & reminders for Vector — design

Date: 2026-12-18
Status: approved by human partner (in conversation)

## Intent & why

The owner wants to tell Vector things like "wake me up at 7" or "remind me
to take my meds in 30 minutes" and have Vector proactively speak at the right
moment — and **keep reminding until acknowledged** ("until I say thank you
or stop"). wire-pod has no scheduler and nothing lets the robot initiate
speech on a timer, so this is new code.

## Behavior (agreed)

- Voice capture via phrases: "wake me up ...", "remind me ...", plus
  management phrases "what are my reminders", "cancel/stop reminding",
  acknowledgment words "thanks", "thank you", "got it", "stop".
- On add: Vector confirms ("Got it, I'll remind you at 7:00" / echoes the
  reminder message).
- On fire: Vector proactively speaks (alarm: "Wake up! It's 7 o'clock";
  reminder: "Reminder: <message>") with its attention animation.
- **Repeats every 5 minutes until acknowledged**, giving up after 30 minutes
  of no acknowledgment. Both constants live at the top of one file.
- Ack (head tap + "thanks"/"thank you"/"got it"/"stop") cancels all pending
  reminders; Vector replies "You're welcome!".
- "what are my reminders" → speaks the pending list; "cancel my reminders"
  cancels.
- Unrecognized time phrasing → spoken "I couldn't understand that time", no
  silent failure.

## Goals / non-goals

Goals: one-shot alarms & reminders; repeat-until-ack; list/cancel; survive
restarts (future re-arm, missed ones announced once at boot).

Non-goals (v1): recurring/"every day" alarms; LLM time parsing (deterministic
parser supports "at 7", "at 7:30", "in 20 minutes", "in an hour", "tomorrow
at 9"); voice snooze beyond manual "in N minutes".

## Constraints

- Repo PR guidelines: minimally invasive, no test bloat (one focused parser
  test file is acceptable; can be excluded from the PR).
- No new web UI pages; phrases handled in code, not via exec scripts.
- Reuse existing speak-to-robot plumbing for firing.
- Must compile on macOS arm64 + Linux with the repo toolchain.

## The how (decided)

- **Approaches considered**: (a) custom intents + exec script + HTTP API —
  rejected: more moving parts (script, endpoints, auth) for the same result;
  (b) phrase hook in the text-processing pipeline + in-process scheduler —
  chosen: smallest surface, no new external surface area, works offline.
- **New package** `chipper/pkg/wirepod/reminders/`:
  - `Reminder{ID, Text, FireAt time.Time, RepeatIntervalMin int, GiveUpAt
    time.Time, IsAlarm bool}` stored as JSON at a path beside custom intents
    (see vars/files.go for the pattern; root-owned runtime dir handled the
    same way).
  - Time parser: `ParseWhen(text string, now time.Time) (time.Time, bool)`
    covering the phrasings above (12h/24h "at H[:MM]", "in N minutes/hours",
    "in an hour", "tomorrow [at ...]", combinations). One compact test file.
  - Scheduler: goroutine ticking every 15s; fires due reminders via the
    existing speak plumbing; schedules repeats while now < GiveUpAt.
  - Persistence + re-arm on boot; missed reminders announced once.
- **Hook point**: transcribed text passes through `ttr.ProcessTextAll` (or
  the preqs intent path just before intent matching / LLM fallback). A single
  `reminders.HandleText(text, botSerial) (handled bool)` call is inserted
  early; when it handles the phrase it speaks via KGSim-equivalent and
  returns true so the normal pipeline is skipped.
- **Firing**: use the same function wire-pod already uses to make Vector
  speak unprompted (the KGSim text path); ESN from the active bot connection
  registry.
- Ack matching: exact/contains match on short acknowledgment phrases only,
  and only when at least one reminder is pending (so "thanks" after normal
  conversation doesn't get eaten).

## Verification

- Parser unit tests (RED→GREEN) for each supported phrasing + rejects.
- `go build ./...` clean.
- Live: add alarm via voice, watch it fire and repeat, ack with "thanks",
  restart mid-reminder to confirm re-arm/missed announcement.