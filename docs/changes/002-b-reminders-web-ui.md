---
status: releasing
loop_target: null
iteration: 2
budgets: {loop_max: 5, redesign_max: 2}
parent: 002-cancellable-reminders-web-ui
children: []
---

# 002-b reminders/alarms index + cancel in the web UI

## Scope assessment

- Thresholds exceeded: none **if** "cancel all" stays out (parent Q2). With a
  cancel-all button the request stays under thresholds too, but it reverses a
  deliberate safety decision from `f0a0ca1`, so it needs explicit sign-off.
- Files (~5): `chipper/pkg/wirepod/reminders/reminders.go` (export list/cancel),
  `chipper/pkg/wirepod/config-ws/webserver.go` (2 handlers + 2 routes),
  `chipper/webroot/index.html` (section + nav tile), `chipper/webroot/js/main.js`
  (fetch/render), `docs/voice-commands.md` + `webroot/commands.html` (mention).
- Packages: 2 Go (`wirepod/reminders`, `config-ws`) + static webroot.
- STT backends / build tags: none.
- Cross-repo (WirePod): none — webroot is served from the chipper tree; Android
  packaging copies `webroot/` verbatim, no build-script change.
- Robot-facing surface: **two new `/api/` routes** on the existing local web
  server (no new port, no protocol change). Persisted state: unchanged schema;
  it becomes writable through HTTP for the first time.

## Problem / motivation

There is currently **no** way to see or cancel what is pending except by
remembering its exact wording or fire time and hoping the parser agrees
(findings D1–D4 of the parent). The web UI already owns other owner-only
controls (Reset Settings, custom intents, Play Audio stop), so it is the natural
home for a reliable "what's nagging me / make it stop".

## Proposed change

**Go — exported surface in `pkg/wirepod/reminders` (minimal, 2 functions):**

- `func List() []Reminder` — copy of pending items sorted by `NextFire`, so the
  HTTP layer never touches the package mutex and cannot deadlock with
  `processDue`. (Copy-out also keeps D5's I/O-under-lock from reaching new code.)
- `func CancelByID(id int) (Reminder, bool)` — removes exactly one pending item
  by its persisted `id`; returns it for the UI's confirmation text. Deliberately
  *not* a bulk operation: the voice-side no-bulk-wipe policy of `f0a0ca1` is
  preserved, and a clicked button is an unambiguous target.

**HTTP — `pkg/wirepod/config-ws/webserver.go`:**

- `GET /api/get_reminders` → `{"reminders":[{"id":3,"esn":"…","text":"…",
  "isAlarm":false,"isTimer":false,"recur":"","nextFire":"2026-12-25T21:45:00-05:00",
  "summary":"take my meds at 9:45 pm"}]}`. Read-only, no body required
  (matches `get_custom_intents_json`), JSON content type.
- `POST /api/cancel_reminder` with `{"id":3}`, behind
  `webguard.RequireJSON` exactly like `remove_custom_intent`; `404`/`400` when no
  such pending id; success returns the summary that was cancelled. Both inherit
  `webguard.Guard` (Host + Origin allow-lists) from `StartWebServer`.

**UI — `webroot/index.html` + `js/main.js`:**

- New nav tile "Reminders" (fontawesome bell) → `section-reminders`, opened with
  the existing `toggleSection` helper.
- Table of pending items: kind icon, summary text, ESN, next-fire time
  (client-formatted, "in 12 min" style), and a **Cancel** button per row that
  POSTs the id and refreshes the list. Empty state: "No pending reminders."
- Auto-refresh every 30 s while the section is open (the scheduler ticks every
  15 s), cleared on section close — no background polling when hidden.

## Alternatives considered

| Option | Pros | Cons | Verdict |
|---|---|---|---|
| A: list + per-item cancel by id (above) | reliable escape hatch; tiny Go surface; keeps voice-side safety policy | one more nav tile | **recommended** |
| B: reuse the voice phrase path from the UI (type "cancel my alarm") | zero new endpoints | re-exposes the exact parser fragility being complained about | reject |
| C: separate `reminders.html` page | more room | new nav/entry point + duplicated chrome for ~4 rows of data | reject (until it grows) |
| D: add "Cancel all" now | one-click relief | reverses a deliberate `f0a0ca1` safety decision; needs your sign-off (parent Q2) | parked, awaiting answer |

## Acceptance criteria (the deliverable)

| # | Criterion | Verified by | Status |
|---|---|---|---|
| AC1 | `GET /api/get_reminders` returns every pending reminder/alarm/timer with id, esn, summary and nextFire; empty store → `{"reminders":[]}` (not 404) | G3 curl + response body | ☐ |
| AC2 | `POST /api/cancel_reminder {"id":N}` removes exactly that item; the item is gone from the next `GET`; unknown id → 4xx and no other item is touched | G3 curl sequence | ☐ |
| AC3 | Both endpoints are rejected by `webguard`: cross-site `Origin`/`Sec-Fetch-Site: cross-site` → 403; `cancel_reminder` with a non-JSON content type → 4xx | G3 curl with forged headers | ☐ |
| AC4 | Web UI: opening the Reminders section lists pending items and clicking Cancel on one removes that row without a page reload; cancelling in the UI stops the 5-minute nag within one scheduler tick (≤15 s) | G3 manual/browser evidence + chipper log | ☐ |
| AC5 | Cancelling by voice still behaves per `002-a`; recurring alarms survive a UI cancel of a *different* item; no reminder is lost across a chipper restart while the UI is open | G3 regression sweep | ☐ |
| AC6 | `go build ./... && go vet ./...` clean with `nolibopusfile` (+ `inbuiltble`) for coqui, vosk and whisper.cpp; existing `pkg/wirepod/reminders` and `config-ws` tests pass | G3 build log | ☐ |
| AC7 | No goroutine per request, no lock held across HTTP I/O (`List` copies out), no new dependency, diff ≤ ~350 lines | G4 lens: concurrency, upstream-fit | ☐ |
| AC8 | `docs/voice-commands.md` + `webroot/commands.html` mention the web UI cancel path (docs stay in sync per repo habit) | G4 doc check | ☐ |

## Risks & rollback

- Concurrency: `List()` must copy under `mu` and return; `CancelByID` must not
  call `speak()` while holding `mu` (avoid extending D5). Verify with `-race` if
  a C compiler is available, else by inspection at G4.
- Security: new write endpoint on a LAN-only server. Mitigations: existing
  `Guard` host/origin allow-list + `RequireJSON`; no robot credentials or ESN
  secrets in the payload beyond the ESN the UI already displays. No auth token
  is added (consistent with every other `/api/` handler here) — flag if you want
  one.
- Persisted state: cancelling writes `reminders.json` via the existing
  `WriteFileAtomic`; no schema change, so rollback/downgrade is safe.
- Rollback: remove 2 routes + 1 HTML section + 2 JS functions; stored data
  unaffected.

## Iteration log

| iter | gate | verdict | findings/routing | delta since last iter |
|---|---|---|---|---|
| 0 | G1 | proposed, awaiting user approval (and parent Q1/Q2) | — | initial |
| 1 | G1 | approved; **bulk cancel button approved** by the user | `CancelAll` exported for the web UI only; the voice-side no-bulk-wipe policy of `f0a0ca1` is untouched. New AC9 below. | parent Q2 answered: "yes allow a bulk cancellation button" |
| 2 | G2 | implemented | 3 routes + 2 exported funcs + UI section; JS syntax checked with node | see diff |
| 4 | G3 | PASS (Linux/WSL) | AC1, AC2, AC3, AC6, AC9 evidenced by `TestReminderEndpoints` (403/415 guards included) | see iteration 2 of the e2e report |
| 5 | G3 | AC4 gap closed | `renderReminders`/`reminderNextLabel` exercised under Node with a DOM stub: 10/10 assertions (indices, summaries, cancel POSTs the right id, empty state, overdue labels). Visual paint still unverified | appended to iteration 2 of the e2e report |
| 6 | G4 | APPROVED (provisional) | zero open blockers/majors; R4 nit fixed. **Not an independent session** — see review caveat | see `002-b-reminders-web-ui-review.md` |
| 3 | G3 | PARTIAL PASS | AC1–AC4 **not evidenced**: `pkg/wirepod/config-ws` cannot compile on this Windows host (pre-existing cgo dep `go-webrtcvad`, identical failure with all changes stashed). Needs a Linux run. No defects found in what could be checked. | see `002-b-reminders-web-ui-e2e.md` |

### Added acceptance criterion

| # | Criterion | Verified by | Status |
|---|---|---|---|
| AC9 | The bulk button requires an explicit confirm, cancels every pending item, reports the count removed, and leaves voice cancellation semantics unchanged (bulk *voice* phrases still get guidance) | G3 test + manual evidence | ☐ |
## Release (Gate 5)

- **Version:** wire-pod has **no git tags at all** (`git tag` is empty), so the
  release series that actually ships is WirePod's `v1.2.x` line, currently at
  `v1.2.34` (`WirePod/android/resources/version`, latest APK
  `WirePod/android/WirePod-1.2.34.apk`). Proposed: **`v1.2.35-rc.1`**.
- **Bump rationale:** MINOR — SemVer 2.0.0 §11 / this project's table puts "new
  HTTP/WS endpoint" at MINOR; `002-b` adds three backward-compatible `/api/`
  routes and a web UI section with no persisted-schema change. `002-a` is
  PATCH-grade on its own; the pair ships as one MINOR. Pre-release (`-rc.1`) per
  the skill's rule for anything not yet verified on real hardware.
- **Pairing:** wire-pod (untagged, HEAD-based) ↔ **WirePod v1.2.35**. WirePod
  embeds chipper via `replace`, so the APK must be rebuilt from a tree that
  contains both children — they cannot ship separately in the Android build.
- **Packaging prerequisite (must not be forgotten):** WirePod bundles a *copy* of
  the webroot at `WirePod/android/resources/webroot/`. Without syncing it, the
  APK gets the endpoints but **no Reminders UI**. A sync would change
  `index.html` (27 lines), `commands.html` (9), `js/main.js` (124) — matching the
  established `chore(android): sync bundled webroot with wire-pod` commits.
- **Pipelines:** WirePod `android/build.sh 1.2.35` (APK, needs NDK — the path this
  device uses); optional `WirePod/.github/workflows/release.yml` on tag `v*` for
  DMG/EXE; wire-pod `docker-publish.yml` is out of scope (dockerfile untouched).
- **Artifacts:** not built yet — the Android build is long and the Docker daemon
  is stopped. Compile-level verification already passed on Linux (build + vet +
  tests, `inbuiltble` included); APK/DMG hashes will be recorded after a build.
- **Tag pushed:** **no** — held at the approval boundary (hard rule: the user
  approves the tag; it is never auto-approved).
