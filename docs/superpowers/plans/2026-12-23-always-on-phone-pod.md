# Always-on phone pod — implementation plan

Date: 2026-12-23
Design: `specs/2026-12-23-always-on-phone-pod-design.md` (D1–D8, S1, R1–R8, V1–V7)
Repos: `WirePod` (app + packaging), `wire-pod` (chipper watchdog)

## Phase 0 — Spike S1 (boot path, ~30 min, device required)

Goal: determine whether `BOOT_COMPLETED → startActivity(GoNativeActivity)`
works on the S9/One UI (Android 10).

- [ ] Build a minimal throwaway APK (or patch current vessel manifest by hand
      via apktool) with: BOOT_COMPLETED receiver that calls
      `startActivity` on the main activity + logs to notification.
- [ ] Install, allow battery-unrestricted + auto-start, reboot, do NOT touch
      phone; check within 2 min whether activity launched (notification/log).
- [ ] Outcome A → proceed with D2/D4 as designed.
      Outcome B → apply fallback ladder (design doc S1b): notification tap-to-
      start for v1; log decision in design doc status line.

## Phase 1 — Go side (WirePod repo) — commit `feat(android): auto-start + restart UX`

- [ ] `android/main.go`:
  - [ ] Extract Start-button goroutine body into `startWirepod()` (TLS config,
        `mdnshandler.PostmDNS()`, jdocs pings, `initwirepod.StartFromProgramInit`).
  - [ ] Auto-call `startWirepod()` at launch when `vars.Config().PastInitialSetup`;
        otherwise still start the web-server path for headless setup.
  - [ ] Replace Start with **Restart**: persist grammar state first, then
        `processreqs.ReloadVosk()` + `initwirepod.RestartServer()`; button
        disabled while a restart is in flight.
  - [ ] Persist grammar toggle: read/write `DataPath/grammar_enabled`
        ("true"/"false"); checkbox initialized from file; write on change.
  - [ ] Status line shows running state + web UI link (keep existing hyprLink).
- [ ] `android/ping.go` (D8): move context creation inside the loop
      (`context.WithTimeout(..., 5*time.Second)` per `PingAllBots` call or per
      robot), log `PullJdocs` errors.
- [ ] `go build ./...` clean in WSL; existing behavior unchanged when launched
      manually without auto-start conditions.

## Phase 2 — Android service layer (WirePod repo) — commit `feat(android): foreground service + boot receiver`

New dir `android/service/src/com/kercre123/wirepod/`:

- [ ] `PodService.java`: channel (low importance, "WirePod pod running"),
      icon via `getIdentifier("icon","mipmap",pkg)` w/ fallback, partial wake
      lock (tag "WirePod::PodService", acquired in onCreate, released in
      onDestroy/onTimeout), `startForeground` immediately, `START_STICKY`,
      idempotent start guard, notification tap → main activity.
- [ ] `BootReceiver.java`: on `BOOT_COMPLETED` → `startForegroundService`
      (+ S1 outcome A: also `startActivity`).
- [ ] `StartupProvider.java`: `ContentProvider` whose `onCreate` calls
      `PodService.start(context)` (idempotent); authority
      `com.kercre123.wirepod.startup`, exported=false.
- [ ] Compile check script (WSL): `javac --release 11 -classpath <android.jar>`
      → `d8 --lib <android.jar> --output . --min-api 21` → `classes2.dex`.

## Phase 3 — Packaging (WirePod repo) — commit `build(android): inject keep-alive service via apktool`

- [ ] `android/build.sh`:
  - [ ] Prereq checks: apktool, javac, d8 path, android.jar (sdkmanager hint
        if missing), fyne CLI version pin (v2.8.5).
  - [ ] After lib assembly, before signing: `apktool d` → patch manifest
        (perms FOREGROUND_SERVICE / RECEIVE_BOOT_COMPLETED / WAKE_LOCK;
        `<service>` PodService exported=false; `<receiver>` BootReceiver with
        BOOT_COMPLETED filter exported=true; `<provider>` StartupProvider) →
        `apktool b --use-aapt2` → append `classes2.dex` via zip → keep final
        `apksigner` step last.
  - [ ] Assertion: decoded vessel smali still contains
        `org/golang/app/GoNativeActivity` (R3 guard); fail loud otherwise.
- [ ] Build `WirePod-1.2.22.apk` in WSL end-to-end; verify signature +
      `unzip -l` shows classes2.dex + patched manifest entries.

## Phase 4 — Chipper watchdog (wire-pod repo) — commit `feat: connection watchdog for robot link`

- [ ] New `chipper/pkg/wirepod/connectionwatchdog/watchdog.go`:
  - [ ] 30 s ticker; per activated robot from `vars.GetBotInfo()`; staleness
        from presence/last-seen data (reuse `vars.MarkBotSeenByIP` bookkeeping
        or add last-seen timestamps).
  - [ ] Probe: injected `probeFunc(esn) error` (default: `botconn.Get` +
        `BatteryState`, fresh 10 s ctx); stale > 60 s → probe; failure →
        `botconn.DialWithGUID` re-dial → IP re-learn (browse `_ankivector._tcp`,
        reuse `sdkapp.RunMDNS` logic or factor it out) → `PostmDNSNow()`.
  - [ ] Exponential backoff (30 s → 5 min cap) while LOST; single-flight per
        robot; log transitions OK→LOST→RECOVERED via logger + LogUI.
  - [ ] No-op when zero activated robots (N4); started from
        `initwirepod.StartChipper` (or `BeginWirepodSpecific`) behind default-on
        flag; env kill-switch `CONNECTION_WATCHDOG_ENABLED=false`.
- [ ] Unit tests with injected probe/redo-funcs (pattern:
      `preqs/feedback_test.go`): stale→probe, fail→redial→recover, backoff cap,
      zero-robots no-op.
- [ ] `go test ./...` + `go vet ./...` clean in container/WSL.

## Phase 5 — Hardware validation (S9)

- [ ] V1 cold install auto-start; V2 60 min screen-off watcher run;
      V3 reboot gate (S1 outcome); V4 Vector reboot → watchdog recovery;
      V5 IP change follow-through; V6 force-stop/relaunch; V7 overnight with
      publisher dead.
- [ ] Long-cap watcher variant (`mdns_watch.py MAX_MIN` bump) for V2/V7.

## Phase 6 — Docs & retirement (WirePod repo) — commit `docs: always-on phone pod`

- [ ] `BUILDING-ANDROID.md`: FGS architecture, phone-settings checklist
      (Unrestricted battery, auto-start allowed, out of deep sleep, DHCP
      reservation, mains power, notifications allowed), force-stop = off-switch,
      correct the stale mDNS caveat (phone advertises on its own — measured),
      publisher retirement note after V7.
- [ ] `DEPLOYMENT-WINDOWS.md`: cross-reference phone-only deployment path.
- [ ] Remove `start-phone-pod.cmd` from Windows Startup after V7 passes
      (keep file for rollback).

## Commit/branch summary

| Repo | Commits |
|------|---------|
| WirePod | Phase 1, 2, 3, 6 |
| wire-pod | Phase 4 (+ design/plan docs committed with Phase 0 outcome) |

Ordering rationale: S1 gate first (it can invalidate D2/D4 shape); Go side and
service layer are independent; packaging last of the code phases because it
consumes both; watchdog parallelizable with Phase 2–3; hardware validation
after builds exist.
