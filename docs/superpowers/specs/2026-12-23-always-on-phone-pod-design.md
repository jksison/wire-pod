# Always-on phone pod (WirePod APK) — architecture review & design

Date: 2026-12-23
Status: **approved by human partner (in conversation); implemented; post-implementation review folded in**
Scope: `WirePod/android/*` (app, packaging) + `wire-pod/chipper` (connection watchdog)

## Intent & why

The Windows deployment box is leaving; the **Samsung S9 becomes the only pod**.
Requirements that follow from that:

1. wire-pod must run **continuously** on the phone — no foreground window, no
   user interaction after boot.
2. It must **survive reboots** without a human pressing Start.
3. Vector must be able to **discover and reach it at any moment** (mDNS).
4. Lost connections to Vector should **heal automatically**.
5. The app UI changes from "press Start" to "it's already running; Restart if
   you need to".

## Evidence base (measured 2026-12-23, S9 @ 10.0.0.201, charging, Wi-Fi)

- **The phone advertises `escapepod._app-proto._tcp.local.` on its own.**
  With the Windows publisher (`publish.py`, pinned `POD_IP=10.0.0.201`) killed
  and 25+ min elapsed (records proven to expire in ~3.5 min without an
  advertiser), the record resolved to 10.0.0.201:8084 exactly while wire-pod
  was confirmed serving (3/3 HTTP `ok`). No other advertiser exists on the
  segment (WSL clean, local port-5353 holders identified as Chrome).
  → `BUILDING-ANDROID.md`'s "phone does not announce" caveat is **stale/wrong**;
  announcements die only when the *process* dies.
- **Keep-alive hold test:** 71/71 watcher samples green over 35 min
  (17:17:40–17:52:40), including ~30 min backgrounded + screen-off while
  charging. Server and mDNS never dropped. Sampling ended because the Windows
  host slept, not because the phone failed.
- **Interpretation:** the S9 (One UI, Android 10) does not kill the app on a
  short timer; earlier apparent "deaths" were Wi-Fi power-save artifacts.
  Survival is *probabilistic*, not guaranteed: reboot, deep Doze (>~1 h),
  memory pressure, and "put unused apps to sleep" remain real failure modes.
- **Connection machinery review** (code): Vector polls pod `/ok` (connCheck)
  continuously; `sdkapp/jdocspinger.go` re-dials stale control connections
  (`botconn.DialWithGUID`) and re-learns robot IP changes via `_ankivector._tcp`
  browsing (`RunMDNS` → `vars.SetBotIP`); `PostmDNS()` re-registers the
  escapepod record every 30 s with a fresh outbound IP. Recovery exists but is
  **reactive** (waits for the robot's next poll). `WirePod/android/ping.go` has
  a bug: its 5 s timeout context is created once and reused forever, so its
  60 s jdocs ping silently no-ops after the first iteration (errors ignored).

## Current state (APK internals, verified from WirePod-1.2.21.apk)

- Vessel = stock `org.golang.app.GoNativeActivity` (x/mobile
  v0.0.0-20231127…); single process; libs: `libWirePod.so`, `libopus.so`,
  `libvosk.so` per ABI. No service, no receiver, no provider.
- `fyne package` builds the vessel from `android/vessel/` (bare Fyne stub);
  `build.sh` swaps in the real c-shared `libWirePod.so`, assembles, signs.
- Go entry is **activity-bound**: x/mobile's GoNativeActivity loads the library
  (manifest metadata) and drives the Go runtime + Fyne window. A plain Java
  service cannot start wire-pod headless with the current structure.

## Requirements

Functional:
- F1 Process kept alive in background/screen-off (foreground service).
- F2 Auto-start after device reboot, no user action (boot receiver → activity
  → Go auto-start; see Spike S1).
- F3 wire-pod server starts automatically at process launch when setup is
  complete; otherwise the 8080 web UI comes up for headless setup.
- F4 Start button → Restart button (re-init STT + `initwirepod.RestartServer()`).
- F5 ~~Grammar toggle persisted across launches (applied at vosk Init time).~~
  **Superseded:** Android STT later moved to whisper.cpp (`base`), which has no
  grammar toggle; the toggle and its persistence were removed. See
  `WirePod/android/docs/whisper-android-plan.md`. (F4's Restart still re-inits
  STT via `processreqs.ReloadVosk()`, which handles whisper.cpp too.)
- F6 mDNS advertisement continuous for as long as the server runs (already
  true via PostmDNS loop; F1/F2 make it continuous in practice).
- F7 Connection watchdog: when Vector's conn-checks go stale, actively probe,
  re-dial, re-learn IP, re-announce mDNS; log state transitions.
- F8 Fix `ping.go` expired-context bug.

Non-functional:
- N1 Purely additive APK patching (no edits to existing smali) for robustness
  across fyne/x-mobile updates.
- N2 One-command build in WSL (`build.sh`), fail-loud on toolchain drift.
- N3 Works on S9 (Android 10) without special permissions beyond standard ones.
- N4 No regression to existing Docker/macOS/Linux deployments (chipper changes
  must be opt-in-safe; watchdog must no-op when no robots configured).

## Key constraint & Spike S1 (the one true unknown)

**The Go runtime starts only when `GoNativeActivity` runs.** Therefore the boot
chain must be: `BOOT_COMPLETED` → … → **activity launch** → Go auto-start →
FGS keeps everything alive. Android 10 restricts background activity starts;
whether `startActivity()` from a boot receiver succeeds on One UI/S9 must be
verified **before** committing to the design (it is the difference between
true headless boot and a semi-manual fallback):

- **S1a (expected):** receiver → `startActivity(GoNativeActivity)` works
  (Samsung's auto-start allowance; many kiosk apps rely on this). Done.
- **S1b fallback ladder** if blocked:
  1. Receiver starts FGS + posts a *normal* notification ("Tap to start pod");
     one tap opens the app. (Reboot recovery becomes semi-manual — still far
     better than today's "nothing runs".)
  2. `USE_FULL_SCREEN_INTENT`-based auto-show (targetSdk 29 requires the
     runtime permission; adds friction, OS-version-sensitive).
  3. Restructure for headless Go start from a service (deep change to how
     x/mobile/fyne entry works; last resort).

S1 is a ~30-minute device experiment, sequenced first in the plan.

## Design decisions

- **D1 Keep-alive = foreground service**, injected into the `fyne package`
  output via apktool (manifest) + `classes2.dex` appended by zip (Java classes
  compiled with javac/d8 from build-tools; ART loads extra dex natively on the
  S9's API 28/29; minSdk 15 legacy-multidex concern is irrelevant in practice,
  documented). Alternatives rejected: custom gradle vessel (replaces the whole
  fyne pipeline — more moving parts), settings-only (no guarantees).
- **D2 Auto-start hook = `ContentProvider.onCreate`** (WorkManager pattern):
  runs on *every* process start regardless of trigger (boot, user launch,
  sticky restart) → starts the FGS idempotently. Zero edits to existing code
  (N1). `BootReceiver` ALSO calls `startForegroundService` explicitly (the
  sanctioned Android 8+ path) — belt and braces.
- **D3 Wake lock:** partial wake lock held for the service's lifetime. The pod
  must answer Vector at any moment; screen-off CPU idle would add latency and
  drop mDNS responsiveness. Documented consequence: **keep the phone plugged
  in**; battery-only operation drains faster (accepted — deployment is mains).
- **D4 Service is a keep-alive only.** It does not host Go (impossible per
  constraint above) and does not run server logic. `START_STICKY` + provider
  make it self-healing. Force-stop remains the documented off-switch.
- **D5 Go-side auto-start (F3):** `main.go` extracts the Start-button goroutine
  into `startWirepod()`; on launch, if `vars.Config().PastInitialSetup` →
  run it automatically (keeps `PostmDNS()`, jdocs pings); else just bring up
  the web server path so setup happens from any browser. Button becomes
  **Restart**: `processreqs.ReloadVosk()` (applies grammar, re-inits STT,
  reloads intents) + `initwirepod.RestartServer()` (chipper gRPC only; web
  server unaffected).
- **D6 Grammar persistence (F5):** tiny file in app data dir
  (`DataPath/grammar_enabled`); checkbox initialized from it at UI build;
  writes on toggle; applied at next vosk Init / Restart.
- **D7 Connection watchdog (F7):** new goroutine in chipper
  (`pkg/wirepod/sdkapp` or small `connectionwatchdog` package), started with
  the server: every 30 s, for each activated robot, if conn-checks stale
  (>60 s per presence data) → active probe (`botconn.Get` + `BatteryState`,
  fresh context) → on failure: `DialWithGUID` re-dial, `RunMDNS`-style IP
  re-learn, `mdnshandler.PostmDNSNow()` re-announce; log transitions
  (`Vector <esn>: OK→LOST→RECOVERED`). Backoff to avoid dial storms. Must
  no-op cleanly with zero robots configured (N4). Unit-testable with injected
  probe functions (pattern: `preqs/feedback_test.go` speakFn).
- **D8 ping.go fix (F8):** create the timeout context per iteration; log
  `PullJdocs` errors instead of dropping them.

## Packaging details (build.sh additions)

1. Prereq checks: `apktool` (apt or jar), `javac` (JDK 17 present),
   `d8` (`build-tools/34.0.0/lib/d8.jar`), `android.jar` platform
   (sdkmanager `platforms;android-29` if missing) — fail loud with install
   hints.
2. Flow (inserted before existing final sign step):
   fyne package → swap libs → **apktool d** assembled APK → patch
   `AndroidManifest.xml` (add `FOREGROUND_SERVICE`, `RECEIVE_BOOT_COMPLETED`,
   `WAKE_LOCK` perms; `<service>`, `<receiver>` (BOOT_COMPLETED),
   `<provider>` (unique authority, exported=false)) → **apktool b** →
   append `classes2.dex` (javac --release 11 → d8) via zip → **apksigner**
   (signs last; v1+v2+v3 as today).
3. `PodService` creates a low-importance notification channel, resolves the
   app icon via `getResources().getIdentifier("icon","mipmap",pkg)` with a
   framework-drawable fallback, holds the wake lock, `START_STICKY`.
   Notification text: "WirePod pod running" (tap opens app).
4. Pin/verify fyne CLI version (v2.8.5) since the manifest patch assumes
   GoNativeActivity naming; fail loudly if the vessel dex no longer contains
   it.

## Risks & mitigations

| # | Risk | Mitigation |
|---|------|-----------|
| R1 | Boot → activity start blocked on Android 10 (S1) | Spike first; fallback ladder above |
| R2 | apktool round-trip corrupts fyne APK subtleties | Manifest-only patching; staged builds (install/launch check before adding service); sign last |
| R3 | fyne/x-mobile update changes vessel shape | Version pin + build-time assertion (grep dex for GoNativeActivity) |
| R4 | Samsung deep-sleep still kills FGS app | Battery-unrestricted + not-in-deep-sleep checklist; START_STICKY self-heal; notification is the canary |
| R5 | Watchdog false positives (brief Wi-Fi blips) dial-storm | Stale threshold 60 s, exponential backoff, single-flight per robot |
| R6 | Wake lock battery drain unplugged | Documented: mains-powered deployment; optional follow-up: charge-only wake lock |
| R7 | Phone IP change breaks Vector→pod | Already self-healing (30 s re-register w/ fresh outbound IP) — covered by F1/F2 continuity |
| R8 | Reboot during OTA/update leaves partial state | Boot receiver retries via START_STICKY; idempotent auto-start |

## Validation plan (hardware, S9)

- V1 Cold install 1.2.22 → app opens → server auto-starts **without pressing
  anything** (when previously set up); notification appears.
- V2 Background 30 min + screen-off 60 min+ → watcher log all green; mDNS
  continuous.
- V3 **Reboot test** (the S1 gate): phone reboots → without touching it,
  server up + advertising within ~2 min; Vector voice session works.
- V4 Vector reboot while pod runs → watchdog logs LOST→RECOVERED; voice works
  again without human action.
- V5 Phone IP change (DHCP renewal / router lease flip) → advertisement
  follows new IP within 60 s; Vector still discovers.
- V6 Force-stop → everything stops (documented off-switch); relaunch →
  auto-start again.
- V7 Overnight run with publisher dead → morning log analysis (decision gate
  for retiring `start-phone-pod.cmd` from Windows Startup).
- Tooling: reuse `mdns_watch.py` pattern (long-cap variant) during V2/V7.

## Rollout & retirement

- Ship as `WirePod-1.2.22.apk`; update `BUILDING-ANDROID.md` (FGS section,
  phone-settings checklist: battery Unrestricted, allow auto-start, keep out
  of deep sleep, DHCP reservation, mains power, notification allowed).
- Keep Windows publisher available until V7 passes; then remove from Startup
  and mark the doc caveat resolved (phone advertises on its own — proven).

## Open questions for the human partner

- Q1 Watchdog (F7/D7) in v1 or follow-up? **Recommend: v1** — small, and it's
  the "heals without me" guarantee.
- Q2 Wake lock always-on (D3) vs charge-only? **Recommend: always-on**, phone
  lives on mains.
- Q3 Overnight validation (V7) required before publisher retirement?
  **Recommend: yes.**
- Q4 Notification copy/importance as proposed ("WirePod pod running", low)?

## Review addendum (post-implementation, 2026-12-23)

Architect + code review of the implementation found and fixed:

- **Multidex crash on API < 21**: the manifest-declared `StartupProvider` lives
  in `classes2.dex`, which ART only loads on API 21+; on older devices the
  provider would `ClassNotFoundException` at process start and crash-loop the
  app. minSdk bumped 15 → 21 via apktool.yml in the injection step (verified:
  `apktool b` writes `<uses-sdk>` from the yml).
- **Exit button vs START_STICKY**: a voluntary `os.Exit(0)` would let the system
  recreate the sticky service and the provider re-anchor the process — without
  an activity the Go runtime never comes back, leaving a zombie process and a
  lying "pod running" notification. The Exit button is repurposed to **Stop pod**
  (`StopServer()`: chipper + mDNS down; config web server and keep-alive stay
  up; **Restart** resumes). Force-stop remains the full off-switch. This avoids
  a JNI bridge or an off-flag state machine.
- Lifecycle flags are `atomic.Bool` (lifecycle goroutine vs UI handlers race);
  the Restart button stays enabled while starting/running (fixes a Wi-Fi-stuck
  dead UI where the button was disabled with no escape); provider/receiver wrap
  service starts in try/catch so keep-alive failures can never crash the app.
- Watchdog: backoff comment corrected to match code (60s → 5min cap); RunMDNS
  dedup-slice growth documented as a bounded, known cost.

Spike S1 (boot → activity launch on One UI/Android 10): **pending device test**.
