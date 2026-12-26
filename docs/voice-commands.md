# Vector Voice Commands Reference

Everything Vector understands out of the box on top of the standard
wire-pod intents. All commands work in natural speech; Whisper/Vosk
transcription quirks (spelled-out numbers, trailing punctuation) are
handled automatically.

Commands are matched after reminders and before the LLM/knowledge path,
so they always win over a chat reply.

---

## ⏱️ Timers

Set a countdown; Vector announces when it's up, once.

| Say | What happens |
| --- | --- |
| "Set a timer for 10 minutes" | Countdown starts; "Your timer is up!" fires at the end |
| "Start a timer for 30 seconds" | Same, in seconds |
| "Set a timer for 2 hours" / "timer for an hour" | Hour-scale timers |

- Numbers may be digits or words ("for ten minutes").
- Timers appear in reminder listings as "timer at 3:45 pm".
- A timer fires exactly once, then disappears — no repeat nagging.

## 🍅 Pomodoro

Focus sessions: 25 minutes of work, then a 5-minute break. Only fully
completed focus blocks count toward the daily total.

| Say | What happens |
| --- | --- |
| "Pomodoro start" / "continue pomodoro" / "resume pomodoro" | Starts a 25-minute focus session, or resumes a paused one |
| "Pomodoro stop" / "pause pomodoro" / "end pomodoro" | Pauses the session, keeping the elapsed progress |
| "Pomodoro report" / "pomodoro count" / just "pomodoro" | Today's completed count + yesterday's, plus current session status |

- When a focus block finishes, Vector announces it ("Pomodoro complete. That's
  3 for today.") and starts the 5-minute break automatically; when the break
  ends he waits for "pomodoro start" before the next one.
- Pausing mid-focus preserves progress — resuming continues where you left
  off. Saying "pomodoro start" while a session is running reports the time
  remaining instead of restarting it.
- Counts reset on their own each day (stored per date in `pomodoro.json`,
  next to `assistantMemory.json`; only today + yesterday are kept). A session
  started before midnight still counts toward the day it started.
- Sessions survive pod restarts: an in-progress block that runs out while
  Vector was off is counted and settled into a break on the next command.

## ⏰ One-shot reminders & alarms

| Say | What happens |
| --- | --- |
| "Remind me to take my meds in 20 minutes" | Reminder with a message |
| "Remind me to call Mom at 7" | Time-based reminder |
| "Wake me up at 6:30 am" | Alarm ("Wake up! It's 6:30 am.") |
| "What are my reminders?" | Reads out everything pending, numbered |
| "Cancel the reminder about the dentist" | Cancels by message content; other reminders are untouched |
| "Cancel my 7 o'clock alarm" / "cancel the timer at 7:23 pm" | Cancels by fire time, and only that kind |
| "Cancel the third one" / "cancel number 2" / "cancel the last alarm" | Cancels by position on the list |
| **Reminders** tile in the web UI | Lists everything pending with a Cancel button per row, plus a bulk button |

- Times understood: "in N minutes/hours", "in an hour", "at H[:MM] [am|pm]",
  "tomorrow (at N)", "noon", "midnight", bare "7 o'clock"/"7am"/"7:23".
- Unacknowledged one-shots repeat every 5 minutes for up to 30 minutes,
  then give up.
- "Remind me in 5 minutes" (no message) is a reminder, not an alarm: it says
  "Here's your reminder." and can be cancelled by name.

### Selective cancellation only

Cancellations must name a target — message content ("about …"), fire time,
recurrence, position on the list, or kind — and all given targets must match.
Bulk phrases like "cancel my reminders" and casual acknowledgments like
"thanks"/"got it" **no longer cancel anything**: they were unsafe (one stray
phrase wiped unrelated reminders). With no target, Vector asks for one; if
nothing matches, nothing is removed. Two safe shortcuts apply: when a single
item is pending it is cancelled by an unnamed phrase, and asking by position
("cancel the third one") always refers to the numbered list.

The web UI's **Reminders** page is the reliable way out when voice can't name
the target: it lists every pending item in the same order voice reads them
(number *n* on the page = "cancel the number n"), cancels one per row, and has a
confirmed "Cancel all" button. That bulk action exists only there — by design, a
click is deliberate and the page is LAN-only, where a stray spoken phrase is not.

## 🔁 Recurring alarms

The deferred v1 feature — alarms that keep going.

| Say | What happens |
| --- | --- |
| "Wake me up every weekday at 7" | Mon–Fri alarm |
| "Wake me every day at 6:30 am" | Daily alarm |
| "Alarm every Saturday at 9" / "every Monday at 8 pm" | Single-day-of-week alarm |
| "Wake me up every weekend at 10" | Sat + Sun alarm |

- Recurring alarms never give up and survive every casual remark — only a
  targeted cancel ("cancel my weekday alarm", "cancel the daily alarm") or an
  exact-time match removes them.
- Occurrences missed while Vector was powered off are silently rescheduled;
  he won't announce a stale 7 am alarm at 3 pm.

## 🌅 Good morning routine

| Say | What happens |
| --- | --- |
| "Good morning" | Spoken bundle: today's date and time + a time-change warning when daylight saving is within 7 days + today's weather in the robot's temperature unit (if configured) + a summary of pending reminders |

Example: *"Good morning! It's Wednesday, December 23, 2026 at 7:02 am. In 5
days, daylight saving time begins and clocks go forward one hour. It's cloudy
and 4 degrees Celsius outside in Toronto. You have no reminders."*

- The weather follows the robot's own temperature setting (Vector app →
  `temp_is_fahrenheit`), and the unit is always spoken — a bare "42 degrees"
  can never be misread as Celsius again.
- The DST warning is computed from the system timezone's real tzdata, so it
  works for any region observing daylight saving (Ontario: clocks forward the
  second Sunday of March, back the first Sunday of November). It stays quiet
  more than 7 days out and says "Today"/"Tomorrow" for the final two.

## 👀 Camera vision

| Say | What happens |
| --- | --- |
| "What do you see?" | Vector takes a photo and your configured LLM describes it aloud |
| "What's in front of you?" | Same (matches "what do you see" phrasing family) |

Requires a knowledge/LLM provider with image support (e.g. local Qwen-VL via
the custom OpenAI-compatible endpoint). Two-to-one hundred second budget per
request; graceful spoken errors if the camera or model is unavailable.

## 🔋 Robot status & charging

| Say | What happens |
| --- | --- |
| "How's your battery?" / "battery status" | "My battery is normal and I'm charging." |
| "Go charge yourself" / "go home" / "return to charger" | Vector drives onto his charging platform |

## 🧠 Memory

Facts you tell Vector are injected into the LLM's system prompt, so free-form
chat actually knows your life.

| Say | What happens |
| --- | --- |
| "Remember that the spare keys are in the drawer" | Stores a fact (up to 50) |
| "What do you remember?" | Reads back a sample of stored facts |
| "Forget everything" | Clears the memory store |

Stored in `assistantMemory.json` next to `reminders.json`.

## 📖 Memory Verse

KJV (King James Version) memory verses from a local library — one new verse
per day, no repeats, with category requests and date recall. The library
ships pre-filled with 250 public-domain KJV verses. See
[MEMORY-VERSE.md](MEMORY-VERSE.md) for details.

| Say | What happens |
| --- | --- |
| "Memory verse" | Reads a verse not read today (random, unbiased) |
| "Memory verse about hope" | Category-filtered request |
| "Give me a love memory verse" | Category before the noun works too |
| "What memory verse did you read today?" | Count + references for today |
| "What memory verses did you read on December 20?" | Most recent Dec 20; rejected if older than the 60-day window |
| "Read the memory verses from yesterday" | Full text of that day's readings, in order |
| "Read them" / "Read the full text" | Follow-up after a recall |

- Categories: praise, love, hope, faith, salvation, prayer, peace, courage,
  wisdom, service. Unknown categories get a spoken list of what's supported.
- A verse is recorded as read when its speech is queued (wire-pod's TTS only
  confirms dispatch, not playback).
- Near-simultaneous requests can't get the same verse (short-lived
  reservations); failed speech releases the reservation and records nothing.
- Reading history keeps today + the previous 59 local days (configurable
  timezone, default America/Toronto) in `verseHistory.json`; the library
  (`verseLibrary.json`) is never purged.
- Add or correct verses via `POST /api/import_memory_verses` (JSON corpus;
  see the guide). The seeded library has 250 references with KJV text.

## 🗣️ Speech speed

| Say | What happens |
| --- | --- |
| "Speak faster" / "Speed up" | Speaking speed step down (lower duration scalar) |
| "Speak slower" / "Slow down" | Speaking speed step up |
| "Speak normally" | Reset to default speed |

- Steps of 0.15, clamped to a scalar range of 0.5–2.0; default is 1.3, and
  the setting persists in `speechRate.json` across reboots.
- Applies to all spoken output (LLM replies, reminders, confirmations);
  expressive flourishes scale relative to your setting.
- Web UI equivalent: **Speech Speed** section on the control page, or
  `POST /api-sdk/set_speech_rate?rate=<0.5..2>` / `GET /api-sdk/get_speech_rate`.

## 🔊 Audio playback & looping

Play Audio lives in the web UI (search bar → a track → Play), not by voice,
but these pieces are part of the same system:

| Where | Control | What it does |
| --- | --- | --- |
| web UI | **Loop** checkbox | When the track ends, Wire-pod restarts playback immediately from its cached copy — the gap is milliseconds, unlike asking Vector to re-stream. Persists across pod restarts. |
| web UI | **Stop** button (or say "stop playing") | Cancels the loop and any active stream. |
| voice | "Stop" / "Stop playing" / "Interrupt" | Same cancel, by voice — see next section. |

A new Play command always replaces whatever was playing (loops included).
Playback runs in the background: Vector keeps listening mid-track, so you
can set up music and then give commands while it plays.

## 🔇 Interrupting Audio

| Say | What happens |
| --- | --- |
| "Stop" / "Stop playing" / "Stop the music" / "Interrupt" | Immediately interrupts any audio Vector is streaming (Play Audio panel, loops included) and confirms with "Stopped." |

- Only active while audio is actually streaming — otherwise "stop" falls
  through to Vector's native stop intent untouched.
- The web UI equivalent: **Stop Audio** button, or
  `POST /api-sdk/stop_sound?serial=<esn>`.
- Limitation: native text-to-speech (chat replies via SayText) can't be
  interrupted this way — Vector's external interface exposes no stop-TTS RPC.
  Tapping his head still interrupts an in-progress LLM response.

## 📏 Long commands

Long commands survive breath pauses: end-of-speech detection waits for a
configurable quiet period (default 500 ms, our run configs use **900 ms**)
before finalizing what you said. Set `STT_PAUSE_TOLERANCE_MS` (env) or
`STT.pause_tolerance_ms` in apiConfig. The firmware closes the mic stream
after ~6 s regardless, which is what keeps the higher tolerance safe.

The end-of-speech log line reports `captured Xms of audio` — if a command
gets truncated, that number tells you whether Vector stopped sending audio
(firmware's ~6 s wall) or transcription lagged behind.

## 🔉 Volume

| Say | What happens |
| --- | --- |
| "Louder" / "Volume up" / "Turn it up" / "Speak up" | One level up (of 5) |
| "Quieter" / "Volume down" / "Turn it down" / "Softer" | One level down |
| "Maximum volume" / "Max volume" | Straight to full |

- The confirmation is spoken *at the new volume*, so you hear the change.
- Levels: low, medium-low, medium, medium-high, high (`SetMasterVolume` RPC).
  The external interface has no volume getter, so the pod tracks its own
  notion of the level (starts at medium, resets on pod restart; Vector's
  physical button changes the real level behind our back).
- This is separate from the web UI's `/api-sdk/volume` slider, which writes
  the persisted `master_volume` setting instead.

## 💬 Small talk

| Say | What happens |
| --- | --- |
| "How are you" / "How's it going" / "What's up" / "How do you do" | Vector answers with our own TTS |

- Needed because on firmware 2.0.1.6076ep the native DDL greeting intents
  produce **no audible response** — there's no DDL cloud to deliver the
  canned reply, so wire-pod speaks instead (matched before native intents).
- Longer questions containing these phrases ("how are you feeling about…")
  still fall through to the LLM.

## 🎲 Fun

| Say | What happens |
| --- | --- |
| "Flip a coin" | Heads or tails |
| "Roll a dice" / "roll a d20" | Random number, spoken |

---

## Implementation notes

- **Continuous conversation (wake-free follow-ups) is not possible on
  firmware 2.0.1.6076ep.** Tested live (Feb 2026): all voice streaming is
  robot-initiated, there is no "start listening" RPC among the 84 external
  interface calls, and the `is_final=false` experiment (KEEP_SESSION_OPEN)
  neither re-opened the mic nor kept a session alive — it additionally
  suppressed Vector's spoken replies. Each utterance requires the wake word.
  The experiment code remains behind the toggle as a documented negative
  result; leave it off.

- Reminders/timers/alarms: `chipper/pkg/wirepod/reminders/` (scheduler in
  `reminders.go`, speech parsing in `parser.go`, selective-cancellation
  matching in `cancel.go`).
- Everything else: `chipper/pkg/wirepod/assistant/` (including the DST
  countdown in `dst.go`), wired into the voice
  pipeline via `ttr.ProcessTextAll` and hooked up in `ttr.LoadPlugins`.
- Phrase matching is exact-prefix/contains on lowercased, de-punctuated
  transcription — extend the switches in `reminders.HandleText` /
  `assistant.HandleText` to add phrases.
- Tests: `reminders_test.go`, `timers_test.go`, `recurring_test.go`,
  `cancel_test.go`, `assistant_test.go`, `dst_test.go`, `pomodoro_test.go`.