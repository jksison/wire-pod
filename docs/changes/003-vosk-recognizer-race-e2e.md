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