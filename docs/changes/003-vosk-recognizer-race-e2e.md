# 003 — vosk recognizer allocation race — E2E test record

## Iteration 1 — verdict: PASS (2026-12-25)

Tester: independent Gate 3 agent (fresh session; no part in design or implementation).
Scope tested: uncommitted diff to `chipper/pkg/wirepod/stt/vosk/Vosk.go` (locks
`model`/`gpRecs`/`grmRecs`/`modelLoaded` access under `recsmu`, adds `releaseRec`,
removes `log.Fatal` on recognizer failure).

### Environment

- Host: Windows; Go builds via WSL Ubuntu-24.04 (`/usr/local/go/bin`, clean PATH),
  `CGO_CFLAGS=-I.../WirePod/android/built-libs/arm64/include`, tag `nolibopusfile`.
- Device: Samsung Galaxy S9 (SM-G960W, Android 10), serial `465850344e413098`,
  adb at `c:/Users/Owner/dev/platform-tools/adb.exe`. STT backend: vosk (arm64).
- APK under test: **v1.2.35** (`com.kercre123.wirepod`) — see finding F-1.

### Commands run (exact, copy-pasteable)

```sh
# A. Build sanity (AC1)
wsl.exe -d Ubuntu-24.04 bash -lc 'export PATH=/usr/local/go/bin:/root/go/bin:/usr/bin:/bin; cd /mnt/c/Users/Owner/dev/wire-pod/chipper; export CGO_CFLAGS="-I/mnt/c/Users/Owner/dev/WirePod/android/built-libs/arm64/include"; go vet ./pkg/wirepod/stt/vosk/ && go build ./pkg/wirepod/stt/vosk/; echo EXIT=$?'
tail -n 40 c:/Users/Owner/dev/build34.log   # + grep/head of same, and build35.log for comparison

# B. Runtime E2E (AC3, AC4) — cycle 1
adb shell pidof com.kercre123.wirepod                    # pre-existing pid 23330
adb shell am force-stop com.kercre123.wirepod
adb logcat -c
adb shell monkey -p com.kercre123.wirepod -c android.intent.category.LAUNCHER 1
sleep 15 && adb shell pidof com.kercre123.wirepod        # -> 23934
adb logcat -d -s Fyne | grep -E 'VOSK initiated successfully|Vosk test|wire-pod started|Voice recognition|Reminders: scheduler|8080|8084|mDNS|Vector'
adb logcat -d -b crash | grep -i 'wirepod\|SIGSEGV'      # -> NO CRASH ENTRIES

# Regression sweep (AC4)
adb forward tcp:18080 tcp:8080
curl -s -o /dev/null -w 'HTTP %{http_code}\n' http://127.0.0.1:18080/   # -> HTTP 200

# Soak >= 60s (AC3)
sleep 70 && adb shell pidof com.kercre123.wirepod        # -> still 23934
adb logcat -d -b crash | grep -i 'wirepod\|SIGSEGV'      # -> NO CRASH ENTRIES

# Restart cycle 2 (AC3)
adb shell am force-stop com.kercre123.wirepod; sleep 2; adb logcat -c
adb shell monkey -p com.kercre123.wirepod -c android.intent.category.LAUNCHER 1
sleep 15 && adb shell pidof com.kercre123.wirepod        # -> new pid 29578
adb logcat -d -s Fyne | grep -E 'VOSK initiated successfully|Vosk test|...'
adb logcat -d -b crash | grep -i 'wirepod\|SIGSEGV'      # -> NO CRASH ENTRIES
```

### AC ledger

| AC | Criterion | Evidence | Verdict |
|----|-----------|----------|---------|
| AC1 | `go vet ./pkg/wirepod/stt/vosk/` clean + arm64 Android cross-build succeeds (EXIT=0, bundled-native-lib verification passes) | WSL vet+build: `EXIT=0` (no diagnostics). `build34.log`: line 132 `OK: libWirePod.so + libvosk.so + libopus.so present for both ABIs.`, final line `Build complete ./WirePod-1.2.34.apk` — reached only under `set -e`, so effectively exit 0, though the log lacks a literal `EXIT=0` echo (see F-1). Companion `build35.log` (same unchanged `Vosk.go`, mtime 21:26:56) ends with explicit `EXIT=0`. Artifact `WirePod-1.2.34.apk` present, 101,123,039 bytes, timestamped 21:31 matching log. | **PASS** |
| AC2 | Lock discipline (full-file scan of every model/recognizer access under `recsmu`) | G4 reviewer, full-file scan | pending G4 |
| AC3 | Runtime stability on SM-G960W: cold start logs "VOSK initiated successfully" + "Vosk test successful!", survives ≥60s soak and restarts, zero SIGSEGV in `logcat -b crash` | Cycle 1 (pid 23934): `VOSK initiated successfully` @22:52:10.556, `Vosk test successful! (Took 1.114215624s)` @22:52:11.671. Soak 70s+: pid still 23934, crash buffer empty before and after. Restart cycle 2 (pid 29578): both lines again (`Vosk test successful! (Took 1.18585625s)`), crash buffer empty; full crash buffer `grep -c wirepod` = 0. | **PASS** |
| AC4 | Regression: voice recognition ready; reminders scheduler starts and processes pending reminders normally; web UI 8080, chipper 8084, mDNS/Vector discovery unaffected | Both cycles log: `Voice recognition: ready`, `Reminders: scheduler started`, `Reminders: loaded 0 reminders` (no error; device had no pending reminders to fire — see F-2), `Listening on: 8084 (robot/2.0.1 TLS)`, `Starting webserver at port 8080`, `Advertising: escapepod.local via mDNS`, `Vector discovered on network, broadcasting mDNS` @~17s after launch. Web UI: HTTP 200 on 8080 via adb forward. Note: the diff touches only `Vosk.go`; no reminder/web/mDNS code changed. | **PASS** |
| AC5 | G4 review APPROVED, zero blockers/majors | G4 artifact | pending G4 |

### Regression sweep results

- Web UI (8080): HTTP 200 on `/` via `adb forward` — OK.
- Chipper server (8084): logged listening in both cycles — OK.
- mDNS: `escapepod.local` advertised; Vector discovered on network — OK.
- Intents/assistant: not exercised beyond startup (no physical robot connected; device test is the target platform for this STT change). The vosk STT path itself was exercised by the built-in recognizer test (`Vosk test successful!`) which transcribes `stttest.pcm` on every cold start — that is the changed code path.

### Findings

- **F-1 (minor, informational; no routing)** — Version expectation drift: the task/plan expected APK v1.2.34 on the device, but the installed build reports `versionName=1.2.35`. Verified this does not weaken any AC: `build35.log` differs from `build34.log` only in reminder web-UI assets (`commands.html`, `main.js`) plus explicit `EXIT=0`/timing lines; `Vosk.go` was unchanged between the two builds (mtime 21:26:56, before both). v1.2.35 contains the exact diff under test, and its log records an explicit `EXIT=0` with the same native-lib verification `OK`. Recorded here per WORKFLOW.md rule 6 rather than silently re-labeling evidence.
- **F-2 (nit, informational; no routing)** — AC4's "processes pending reminders normally" could only be evidenced as far as "scheduler started + loaded 0 reminders, no errors": the device has no pending reminders and the reminder API is websocket-driven, so no live reminder firing was observed. The diff does not touch any reminder code (out of scope per proposal), so this is a limitation of observable evidence, not a defect signal.

### Routing

None — verdict PASS. No findings require G1/G2 action. AC2 and AC5 proceed to Gate 4 as planned.

### Final verdict

**PASS** — AC1 PASS, AC3 PASS, AC4 PASS; AC2/AC5 pending G4 (by design). All behavioral G3 ACs have observed runtime evidence; zero crashes across cold start, ≥60s soak, and a full restart cycle on the target device.

---

## Iteration 1 (re-verification run) — verdict: PASS (2026-12-25)

Tester: independent Gate 3 agent, fresh session (no part in design,
implementation, or prior testing). Appended per skill rule — the iteration-1
section above is preserved untouched. This run re-verifies the **final** change
state and was requested with a task description that pre-dated the repo's
current state; discrepancies are recorded honestly below (F-3, F-4) rather
than papered over (WORKFLOW.md rule 6).

### Scope actually tested (differs from task premise — see F-3/F-4)

- Task described "uncommitted changes to `chipper/pkg/wirepod/stt/vosk/Vosk.go`".
  Reality: `git diff` shows **no** uncommitted change to `Vosk.go`; the fix is
  committed as `2fa6b3f` ("fix(stt): serialize vosk recognizer allocation to
  fix startup SIGSEGV race", +88/−48, Vosk.go only) and the working tree for
  that file matches HEAD (`git diff HEAD -- chipper/pkg/wirepod/stt/vosk/Vosk.go`
  empty). The committed file includes the G2-iteration-2 R1 fix (nil guard at
  `Vosk.go:240`, confirmed by grep and read).
- Task said device had APK v1.2.34 installed. Reality: installed build reports
  **versionName=1.2.37** (lastUpdateTime 2026-12-25 23:43:09); device
  `base.apk` size 101,139,423 bytes == local `WirePod/android/WirePod-1.2.37.apk`
  exactly. `Vosk.go` mtime (23:00:14) precedes build37 (23:42), so the
  installed APK was built from precisely the code state under test — including
  the R1 guard, which builds 34/35 (pre-23:00) did **not** contain. Testing
  v1.2.37 is therefore the stronger evidence for the final state; build34.log
  is still cited for AC1 as instructed, with its limitation noted (F-4).

### Environment

- Host: Windows; Go builds via WSL Ubuntu-24.04 (`/usr/local/go/bin`, clean
  PATH — no `$PATH` reuse), `CGO_CFLAGS=-I.../WirePod/android/built-libs/arm64/include`.
- Device: Samsung Galaxy S9 (SM-G960W, Android 10), serial `465850344e413098`,
  adb at `c:/Users/Owner/dev/platform-tools/adb.exe`. STT backend: vosk (arm64).
- APK under test: **v1.2.37** (`com.kercre123.wirepod`) — see F-4.

### Commands run (exact, copy-pasteable)

```sh
# A. Build sanity (AC1)
wsl.exe -d Ubuntu-24.04 bash -lc 'export PATH=/usr/local/go/bin:/root/go/bin:/usr/bin:/bin; cd /mnt/c/Users/Owner/dev/wire-pod/chipper; export CGO_CFLAGS="-I/mnt/c/Users/Owner/dev/WirePod/android/built-libs/arm64/include"; go vet ./pkg/wirepod/stt/vosk/ && go build ./pkg/wirepod/stt/vosk/; echo EXIT=$?'
# -> EXIT=0, no diagnostics (final committed Vosk.go incl. R1 guard)
tail -n 45 c:/Users/Owner/dev/build34.log ; grep -n "EXIT\|OK:\|Build complete" c:/Users/Owner/dev/build34.log
tail/grep/diff of build37.log vs build34.log        # see F-4
stat -c '%y %n' .../Vosk.go .../WirePod-1.2.34.apk .../WirePod-1.2.37.apk

# B. Runtime E2E (AC3, AC4) — cycle 1
adb shell pidof com.kercre123.wirepod                    # pre-existing pid 31199
adb shell am force-stop com.kercre123.wirepod; sleep 2; adb logcat -c
adb shell monkey -p com.kercre123.wirepod -c android.intent.category.LAUNCHER 1
sleep 15 && adb shell pidof com.kercre123.wirepod        # -> 31827
adb logcat -d -s Fyne | grep -E 'VOSK initiated|Vosk test|wire-pod started|Voice recognition|Reminders|8080|8084|mDNS|Vector|Advertising'
adb logcat -d -b crash | grep -ci wirepod                # -> 0

# Regression sweep (AC4)
adb forward tcp:18080 tcp:8080
curl -s -o /dev/null -w 'HTTP %{http_code}\n' http://127.0.0.1:18080/   # -> HTTP 200

# Soak >= 60s (AC3)
sleep 70 && adb shell pidof com.kercre123.wirepod        # -> still 31827
adb logcat -d -b crash | grep -ci wirepod                # -> 0
adb logcat -d -s Fyne | grep -i reminder                 # live command observed (below)

# Restart cycle 2 (AC3)
adb shell am force-stop com.kercre123.wirepod; sleep 2; adb logcat -c
adb shell monkey -p com.kercre123.wirepod -c android.intent.category.LAUNCHER 1
sleep 15 && adb shell pidof com.kercre123.wirepod        # -> new pid 5818
adb logcat -d -s Fyne | grep -E '...'                    # all startup lines again
adb logcat -d -b crash | grep -ci wirepod                # -> 0

# Installed-artifact verification
adb shell pm path com.kercre123.wirepod                  # -> /data/app/.../base.apk
MSYS_NO_PATHCONV=1 adb shell "ls -l '<codePath>'"        # 101139423 bytes == local WirePod-1.2.37.apk
```

### AC ledger

| AC | Criterion | Evidence | Verdict |
|----|-----------|----------|---------|
| AC1 | `go vet ./pkg/wirepod/stt/vosk/` clean + arm64 Android cross-build succeeds (EXIT=0, bundled-native-lib verification passes) | WSL vet+build on final committed state: no diagnostics, **EXIT=0**. `build34.log` line 132: `OK: libWirePod.so + libvosk.so + libopus.so present for both ABIs.`, final line `Build complete ./WirePod-1.2.34.apk` (reached under `set -e`; no literal `EXIT=0` echo — see F-4). `build37.log` (the build actually installed) shows the identical `OK:` verification + `Build complete ./WirePod-1.2.37.apk`, and was built from the final `Vosk.go` (mtime 23:00:14 < 23:42 build). Installed `base.apk` byte-size matches the local v1.2.37 artifact exactly. | **PASS** |
| AC2 | Lock discipline: all model/recognizer access under `recsmu` | G4 reviewer, full-file scan | pending G4 (note: a G4 artifact already exists in `003-vosk-recognizer-race-review.md`, iteration 2 = APPROVED — outside this gate's remit; recorded for the orchestrator) |
| AC3 | Runtime stability on SM-G960W: cold start logs "VOSK initiated successfully" + "Vosk test successful!", survives ≥60s soak and restarts, zero SIGSEGV in `logcat -b crash` | Cycle 1 (pid 31827): `VOSK initiated successfully` @23:51:28.016; `Vosk test successful! (Took 1.22921953s)` @23:51:29.245; `wire-pod started successfully!` @23:51:29.248. Soak 23:51:51→23:53:02 (71s): pid still 31827, crash-buffer wirepod count 0 before and after. Restart cycle 2 (pid 5818): both lines again (`Vosk test successful! (Took 1.176297759s)`), crash-buffer count 0. | **PASS** |
| AC4 | Regression: voice recognition ready; reminders scheduler starts and processes pending reminders normally; web UI 8080, chipper 8084, mDNS/Vector discovery unaffected | Both cycles log: `Voice recognition: ready`, `Reminders: scheduler started`, `Reminders: loaded 2 reminders`, `Listening on: 8084 (robot/2.0.1 TLS)`, `Starting webserver at port 8080`, `Advertising: escapepod.local via mDNS`, `Vector discovered on network, broadcasting mDNS` (~6s post-launch). **Live reminder processing observed during soak** (improvement over iteration 1's F-2): @23:51:56.991 `Bot 00802d1e Transcribed text: cancel second reminder` → `Reminders [23:51:56]: speaking to 00802d1e: There is no number 2 — I only have 1.` → `handled as reminder command.` — this also exercises the vosk STT path on live audio, not just the boot-time `stttest.pcm`. Web UI: HTTP 200 on 8080 via adb forward. | **PASS** |
| AC5 | G4 review APPROVED, zero blockers/majors | G4 artifact | pending G4 (same note as AC2) |

### Regression sweep results

- Web UI (8080): HTTP 200 on `/` via `adb forward` — OK.
- Chipper server (8084): logged listening in both cycles — OK.
- mDNS: `escapepod.local` advertised; `Vector discovered on network` — OK.
- Assistant/intent path: a real voice command was transcribed and routed to the
  reminder handler during the soak (log excerpts above) — OK. No physical Vector
  robot attached to this host; the S9 device is the target platform for this
  STT change.

### Findings

- **F-3 (informational; no routing)** — Task premise drift: the task described
  uncommitted `Vosk.go` changes; the actual state is committed (`2fa6b3f`) with
  a clean working tree for that file. The tested artifact is the committed final
  state (incl. the R1 nil guard). No AC weakened or skipped.
- **F-4 (informational/minor; no routing)** — Version drift vs task text: task
  cited v1.2.34/build34.log; device actually runs v1.2.37 (built 23:42 from the
  final `Vosk.go`, verified by size match + timestamps). `build34.log` predates
  the R1-guard edit (Vosk.go mtime 23:00 > build34 21:31), so it evidences the
  pre-guard state; `build37.log` evidences the final state. Neither log carries
  a literal `EXIT=0` echo (both reach `Build complete` + native-lib `OK:` under
  `set -e`; iteration-1's F-1 noted build35.log did carry an explicit `EXIT=0`).
  The host-side WSL vet+build on the final state (EXIT=0) plus the size/timestamp
  match close AC1 without weakening it.
- **F-5 (nit, informational; no routing)** — Iteration 1's F-2 limitation
  ("no pending reminders to fire") is resolved in this run: 2 reminders were
  loaded and one live voice command was processed end-to-end during the soak.

### Routing

None — verdict PASS. No findings require G1/G2 action.

### Final verdict

**PASS** — AC1 PASS, AC3 PASS, AC4 PASS (all with observed runtime evidence on
the target device); AC2/AC5 marked pending G4 per gate remit. Zero crashes in
the crash buffer across cold start, a 71s soak, and a full restart cycle;
no new SIGSEGV/SEGV entries attributable to this run; live STT + reminder
handling observed healthy.