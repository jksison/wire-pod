# Wire-pod deployment guide: macOS (dev) → Windows + Docker (target)

Status: working document. Written 2026-12-20 from a live dev setup on macOS.

## 1. What exists today (reference environment)

Development happens on a MacBook (Apple Silicon, macOS):

- wire-pod runs **natively** via `chipper/start.sh` (no sudo needed — macOS allows
  non-root processes to bind ports 80/443; `go run`, so every restart recompiles.
  Env lives in the gitignored `chipper/source.sh`: `STT_SERVICE=whisper.cpp`,
  `WHISPER_MODEL=small`, `STT_LANGUAGE=en-US`, `STT_PAUSE_TOLERANCE_MS=900`)
- **Docker's VM breaks mDNS discovery** — Vector must reach the pod via LAN IP,
  and Docker Desktop's virtualized networking has proven unreliable for the
  robot's registration. Native runs are the reliable dev path.
- STT: **whisper.cpp small** (Metal GPU acceleration), configured in `chipper/source.sh`:
  `STT_SERVICE=whisper.cpp`, `WHISPER_MODEL=small`, `STT_LANGUAGE=en-US`
- LLM: remote Qwen model over Tailscale —
  `knowledge.provider=custom`, endpoint `http://lambda-vector.bilby-dragon.ts.net:8002/v1`
- Weather: Open-Meteo provider (no API key), added in our fork
- Alarms/reminders: custom feature in our fork (repeat every 5 min until acknowledged)
- Robot: Vector 1.0, serial `00802d1e`, discovers wire-pod via mDNS
  (`escapepod._app-proto._tcp`, port 8084)

### Local modifications (in this fork, NOT upstream)

| Branch | Contents |
|---|---|
| `open-meteo-weather` | whisper.cpp macOS build fixes, graceful EOF handling (firmware cuts mic at ~6 s), VAD pause tolerance 0.5 s, Open-Meteo weather provider + UI |
| `alarms-reminders` | alarms/reminders feature, number-word time parsing ("two minutes"), audible failure feedback, thinking animation during LLM wait |
| `docker-whisper` | Docker image builds BOTH vosk and whisper.cpp engines; runtime engine selection via `STT_SERVICE`; model auto-download; `TZ` support. **Stacked on the two branches above — deploy from this one.** |

All work is pushed to `git@github.com:jksison/wire-pod.git`.

## 2. Deployment on Windows (Docker)

### Prerequisites

- Windows 10/11 with **WSL2 + Docker Desktop** (give it ≥4 GB RAM, 2+ CPUs)
- Tailscale installed on the Windows host (for the LLM endpoint; see §5)
- Git

### Steps

```powershell
git clone https://github.com/jksison/wire-pod
cd wire-pod
# Or just run `setup.bat` from the repo root: it walks through this guide
# interactively (checks git/WSL2/Docker, builds, starts) and never installs
# anything without a prompt.
# main now carries everything the docker-whisper branch had, plus later fixes
# EDIT compose.yaml first: set TZ to your timezone!
docker compose build     # must build locally; do NOT let it pull ghcr.io upstream image
docker compose up -d
```

> **Can you just run `start.sh` on Windows?** No. It's a bash script for
> macOS/Linux, and the native build targets those platforms — there is no
> supported Windows-native path. On Windows use one of:
> 1. **Docker Desktop (recommended)** — the steps below; everything is
>    containerized, no toolchain needed.
> 2. **WSL2 + native build** — possible but rough: mDNS discovery across the
>    WSL2/host boundary needs `network_mode: host`-style setup or mirroring,
>    and Metal GPU acceleration doesn't exist (CPU whisper only, same as
>    Docker).
>
> Either way the container/WSL2 must be able to answer the robot's mDNS query
> on port 8084, which is the fiddly part.

First start downloads the whisper model (~462 MB for `small`) into the Docker volume —
one time.

### Configuration after first boot (web UI at http://localhost)

The repo contains **no secrets and no config** (gitignored by design). Re-enter once:

1. **LLM**: AI provider → Custom →
   endpoint `http://lambda-vector.bilby-dragon.ts.net:8002/v1`, key as configured, model name
2. **Weather**: provider → Open-Meteo (no key needed)
3. Robot setup/pairing as per standard wire-pod flow

Optional transcription tuning (env vars in compose.yaml or a `.env` file):
- `STT_VOCAB` — extra words to bias whisper toward, comma-separated
- `WHISPER_BEAM_SIZE=5` — beam search: more accurate, slower (default greedy)
- `STT_PAUSE_TOLERANCE_MS` — silence window that ends an utterance (default 900 here)

Config persists in the `wire-pod-data` Docker volume (incl. `apiConfig.json`,
`reminders.json`) across container rebuilds.

### Ports

| Port | Who uses it | Movable? |
|---|---|---|
| 8084, 443 | **Robot** RPC (mDNS discovery expects 8084) | ❌ keep |
| 80, 443 | Web UI / setup | ✅ remap in compose if something owns :80 (e.g. `"8081:80"`) |
| 8080 | Setup/status API | ✅ |

Windows Firewall: allow Docker Desktop on **private** networks on first run, or the
robot cannot reach 8084.

### Differences from the macOS dev environment

| Aspect | macOS (dev) | Windows (Docker) |
|---|---|---|
| whisper.cpp acceleration | Metal GPU | **CPU only** — if transcription feels slow, set `WHISPER_MODEL: base` in compose.yaml |
| Fallback STT | vosk available | vosk available (`STT_SERVICE: vosk`, no rebuild needed) |
| wire-pod lifecycle | manual `./start.sh` | Docker `restart: unless-stopped` (automatic) |
| Config editing | edit `source.sh` / web UI | web UI only (files live in volume) |
| Timezone | system clock | **`TZ` env var in compose.yaml — set it or alarms fire at wrong times** |
| macOS power tweaks (§4) | pmset | Windows equivalents (§4) |

## 3. Server ↔ Vector reliability checklist

Most "unreliability" is actually the **firmware mic-stream cutoff (~6 s)**, not the
network (see §6). These items fix the residual instability:

### Robot placement & radio
- [ ] Vector's Wi-Fi is **2.4 GHz only** with a weak antenna — cannot be changed
- [ ] Dock in good coverage: center of the house, not a corner, not behind the TV

### Router
- [ ] Fix a clean **20 MHz channel** on 2.4 GHz (1, 6, or 11 — pick least congested)
- [ ] **Disable band steering** / split 2.4 and 5 GHz SSIDs if merged (flapping drops TLS sessions)
- [ ] AP isolation **off**; WMM/QoS on

### Addressing
- [ ] **DHCP reservations** for Vector AND the wire-pod host (by MAC) — stale IPs cause
      discovery/config mysteries

### One-brain rule
- [ ] **Exactly one wire-pod advertising on the LAN.** Two `escapepod` mDNS advertisers =
      robot connects to the wrong brain. When testing Windows deployment, STOP the Mac's
      copy first (`Ctrl+C` / kill the process)

### Tailscale (for the LLM)
- [ ] Tailscale running on the wire-pod host before voice use; a down tunnel turns every
      unmatched question into a spoken error
- [ ] Inside Docker, `*.ts.net` may not resolve → either host networking
      (`network_mode: host`) or use the tailnet IP (100.x) in the LLM endpoint field

## 4. Host power management (keep the brain awake)

### Windows (target)
```powershell
# plugged-in: never sleep, no hibernation (run in elevated PowerShell)
powercfg /change standby-timeout-ac 0
powercfg /change hibernate-timeout-ac 0
```
- [ ] Device Manager → network/Wi-Fi adapters → Properties → Power Management →
      **uncheck** "Allow the computer to turn off this device"
- [ ] Docker Desktop → Settings → General → "Start Docker Desktop when you sign in"
- [ ] Consider disabling Windows fast-startup on a always-on box

### macOS (dev, for reference — needs sudo)
```bash
sudo pmset -c sleep 0 disksleep 0
sudo pmset -c powernap 0
```

A napping/sleeping host = late alarm fires and dropped audio streams.

## 5. Feature dependency matrix

| Component down | Weather | Reminders | LLM chat |
|---|---|---|---|
| LLM server | ✅ | ✅ | ❌ (spoken error, not silence) |
| Internet | ❌ (graceful message) | ✅* | ❌ |
| wire-pod | ❌ | ❌ | ❌ |

\* missed reminders are announced once when wire-pod restarts.

Vector has no onboard brain: **wire-pod down = robot is a paperweight.** Keep the
process alive (Docker handles this on Windows).

## 6. Known limitations (firmware-level, not fixable in wire-pod)

1. **Mic stream cutoff ~6 s** (`kStreamingTimeout_ms` in Vector firmware). Long
   sentences get truncated; wire-pod transcribes what it captured (our EOF fix), but
   the ceiling remains. Only fix: WireOS firmware rebuild (os-vector/wire-os-victor).
2. **No remote wake**: a sleeping Vector cannot be woken over RPC/intent — there is
   no wake API. Alarms fire on time but *speak* the moment he next wakes (tap counts).
   Possible future WireOS change.
3. **Only one escape pod per robot** at a time.

## 7. Verification checklist after deployment

- [ ] `docker compose ps` — container up, healthcheck passing
- [ ] Web UI loads; bot status shows Vector connected
- [ ] Voice command works ("what time is it")
- [ ] "Wake me up in 2 minutes" → confirmation → fires (Vector awake) → "thanks" cancels
- [ ] "What's the weather" / "weather in Chicago tomorrow" → real data
- [ ] Restart container mid-reminder → missed reminder announced once
- [ ] Only one wire-pod on LAN during all of the above