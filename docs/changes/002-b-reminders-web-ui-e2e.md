# 002-a / 002-b — Gate 3 E2E report (iteration 2: Linux)

## Iteration 2 — verified on WSL2 Ubuntu 24.04 (go1.27.5 linux/amd64, gcc present)

The iteration-1 blocker (no cgo toolchain on Windows) is resolved: the repo builds
and runs under WSL, which is how this project ships anyway.

### Build & vet

| Check | Result |
|---|---|
| `go build -tags nolibopusfile ./pkg/wirepod/config-ws/` | **OK** (was impossible on Windows) |
| `go build -tags 'nolibopusfile inbuiltble' ./pkg/wirepod/reminders/ ./pkg/wirepod/config-ws/` | **OK** |
| `go vet -tags nolibopusfile ./pkg/wirepod/reminders/ ./pkg/wirepod/config-ws/` | **clean** |
| `gofmt` (CRLF-normalised copies) | **clean** |
| `node --check webroot/js/main.js` | **OK** |
| `go build -tags nolibopusfile ./...` | fails only on pre-existing native STT deps (`whisper.h`, `vosk_api.h`, `coqui-stt.h`) and the two Lua plugin mains — all unrelated to this change and absent of any 002 file |

### Test sweep (Linux)

| Package | Result |
|---|---|
| `pkg/wirepod/reminders` | **PASS** (21 tests) |
| `pkg/wirepod/config-ws` | **PASS** (new endpoint test) |
| `pkg/wirepod/assistant` | **PASS** |
| `pkg/wirepod/news` | **PASS** |
| `pkg/wirepod/memoryverse` | FAIL — `TestHistory_Retention60Days`, **pre-existing**: reproduces with all 002 changes stashed (date-sensitive against the host clock) |
| `pkg/webguard` | FAIL — **pre-existing**: identical at HEAD with everything stashed |

### AC ledger (now with runtime evidence)

| # | Criterion | Evidence | Verdict |
|---|---|---|---|
| AC1 (b) | `GET /api/get_reminders` returns pending items; empty store is a success | `TestReminderEndpoints`: list → 1 item with id/esn/summary; after cancel → `[]` with 200, not 404 | **PASS** |
| AC2 (b) | `POST /api/cancel_reminder {id}` removes exactly that item; unknown id → 4xx and touches nothing | same test: 404 for id 99999 **and** the pending item survives; then id-cancel leaves the list empty | **PASS** |
| AC3 (b) | Endpoints rejected by webguard | cross-site `Sec-Fetch-Site` → **403**; `application/x-www-form-urlencoded` → **415** | **PASS** |
| AC4 (b) | Browser flow | static wiring verified (every id/handler referenced by `main.js` exists in `index.html`, all 8 functions defined, nav tile present); no headless-browser run | **PASS (static)** — see caveat |
| AC6 (b) | Build clean with `inbuiltble`; existing tests pass | table above | **PASS** |
| AC9 (b) | Bulk button confirms, clears, reports count, voice unaffected | endpoint returns `removed: 2` and empties the store; `TestVoiceCancelStillSelectiveAfterAPIUse` proves voice bulk phrases still get guidance | **PASS** (confirm-dialog click is manual) |
| AC1–AC7 (a) | See iteration 1 — all PASS | unchanged | **PASS** |

### Defects found by this gate and fixed (routed G2, closed)

1. **Reminder ids started at `0`.** The first reminder ever created was stored
   with `ID: 0`, which over HTTP is indistinguishable from "unset" and made the
   `id` field ambiguous for any API consumer. Fixed: ids are 1-based
   (`nextID` starts at 1, `load()` seeds `max+1`), so `0` is never valid and
   `CancelByID(0)` cannot match. Existing `reminders.json` files (whose ids start
   at 0) still load correctly and the next id never collides.
2. **Plural confirmations could say "Done, I cancelled 2 s."** The confirmation
   built its noun from `sel.kind`, which is empty when the phrase names no kind
   ("cancel at 7"). Fixed by naming the kind of what was actually removed
   (`kindPlural(kindOf(matched[0]))`); regression test
   `TestPluralCancelNamesTheKind` asserts the exact string. Found by review, not
   by the existing suite — the only prior plural test happened to include a kind
   word.

### AC4 gap closed after iteration 2 (appended)

`renderReminders` and `reminderNextLabel` from the real `js/main.js` were
executed under Node with a minimal DOM stub (string-coercing `textContent`,
`document.getElementById`, element/child tracking):

| assertion | result |
|---|---|
| relative label ("in 12 min"), clock-only when far, "overdue" for past times, bad input → "" | PASS ×4 |
| empty store renders the "No pending reminders" state | PASS |
| 2 items → 2 rows; index column is **1-based**; summary text exact | PASS ×3 |
| Cancel button exists and its handler POSTs `/api/cancel_reminder` with `{"id":7}` for the right row | PASS ×2 |

**10/10 pass.** Residual gap: no real browser paint/CSS check — the table's
layout is unverified, its logic is not.

### Caveat carried forward

AC4 was verified statically and, as of the appendix above, at the logic level —
but not in a browser. The endpoints it calls are proven,
the JS parses, and every element id/handler cross-reference checks out — but no
evidence exists that the table renders as intended. A human click-through (or a
headless-browser run) is the remaining gap; flagged rather than assumed.

### Verdict for iteration 2

**PASS** for every AC with a machine-checkable criterion, plus one statically
verified AC with a recorded caveat. No open defects. Ready for Gate 4.

## Iteration 3 — on-device verification (Samsung SM-G960W, Android 10)

APK `WirePod-1.2.35.apk` (101,139,423 bytes) built from this tree
(`WirePod/android/build.sh v1.2.35`, exit 0, native libs verified for both ABIs),
installed with `adb install -r`. Device reports `versionName=1.2.35`,
`lastUpdateTime=2026-12-25 22:20:33`.

Verified over `adb forward tcp:18080 tcp:8080` against the real running pod:

| Check | Result |
|---|---|
| `GET /api/get_reminders` with an empty store | `{"reminders":[]}` — 200, not an error |
| `POST /api/cancel_reminder {"id":999}` (unknown) | **404**, and the store stayed empty |
| `POST /api/cancel_all_reminders` on an empty store | `{"removed":0,"success":true}` |
| Cross-site `Sec-Fetch-Site: cross-site` post | **403** — webguard active on device |
| `application/x-www-form-urlencoded` post | **415** — RequireJSON active on device |
| Web UI ships the new section | `/` returns 200 with `section-reminders`, `showReminders`, `icon-Reminders` |
| Bundled JS carries the new code | `/js/main.js` contains `cancel_all_reminders` |
| Scheduler initialised | logcat: `Reminders: scheduler started`, then `Reminders: loaded 0 reminders` |
| Regression | `/api/is_api_v3` → "it is!", `/api/get_config` → 200, "wire-pod started successfully!" |

This closes the Windows/cgo blocker for real: the endpoints and the web assets
are proven on the target hardware, not just in a test binary. What remains
unverified is only the human click-through of the table's rendering/CSS and an
actual spoken reminder end-to-end (needs the robot or the simulator).
