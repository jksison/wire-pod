# Design: fresh-checkout setup for whisper.cpp (Ubuntu) + guided Windows bootstrap

Status: approved approach (native Windows rejected; Docker/WSL bootstrap chosen).
Date: 2026-12-21.

## Intent

Checking this repo out on another machine must produce a working wire-pod with
whisper.cpp **small** STT:

- **Ubuntu**: `./setup.sh` (interactive, pick whisper.cpp + small) then
  `chipper/start.sh` works — today the whisper.cpp branch of `setup.sh` links
  against stale paths and would fail on a fresh checkout.
- **Windows**: a new `setup.bat` walks the user through the proven
  Docker Desktop / WSL2 route (per `docs/DEPLOYMENT-WINDOWS.md`) instead of a
  native build, which this fork does not support.

## Non-goals

- Native Windows builds (no MinGW/cgo/MSVC work).
- Changing the STT engine selection UX beyond the whisper.cpp branch.
- Touching the running macOS dev environment's existing `whisper.cpp/build_go`
  layout (changes only affect *fresh* setups).

## Changes

### 1. `setup.sh` — whisper.cpp asset branch (~lines 193–233)

Mirror the proven Docker build (`dockerfile:134–155`):

- Clone `https://github.com/ggml-org/whisper.cpp.git` (same pinned commit
  `7fd6fa80…`; ggerganov URL kept working only via redirect).
- Model prompt: empty input defaults to **small** (instead of re-prompting
  forever); recommendation text changes from tiny to small; validation kept.
- Build with static libs and no OpenMP, matching Docker so no runtime
  `LD_LIBRARY_PATH` juggling is needed:
  `cmake -B build_go -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF
  -DGGML_OPENMP=OFF -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_EXAMPLES=OFF`
  plus the aarch64 arch flags (`-DGGML_NATIVE=OFF
  -DGGML_CPU_ARM_ARCH=armv8.2-a+dotprod+i8mm`) on arm64, as in the Dockerfile.

### 2. `setup.sh` — chipper binary build branch (~lines 550–558)

Fix the stale CGO paths (currently `-L../whisper.cpp`, which no longer exists
in current whisper.cpp layouts):

- `CGO_CFLAGS="-I../whisper.cpp -I../whisper.cpp/include -I../whisper.cpp/ggml/include"`
- `CGO_LDFLAGS="-L../whisper.cpp/build_go -L../whisper.cpp/build_go/src -L../whisper.cpp/build_go/ggml/src"`

### 3. `chipper/start.sh` — whisper.cpp runtime branch

- Add the missing `-L…/build_go/ggml/src` to `CGO_LDFLAGS` (currently only
  `build_go/src`, so `libggml` symbols won't resolve on a fresh checkout) and
  the ggml include dirs to `CGO_CFLAGS`. Static build means the rpath flags
  become unnecessary but are left in place (harmless).

### 4. New `setup.bat` (repo root) — guided Docker/WSL bootstrap for Windows

Plain cmd batch, no auto-installs without an explicit y/n prompt:

1. Check `git`, `docker version`, `wsl --status`; explain what's missing.
2. If Docker Desktop absent: offer `winget install -e --id Docker.DockerDesktop`
   (prompt first), then tell the user to finish setup + enable the WSL2 backend.
3. Remind: edit `TZ` in `compose.yaml`.
4. Run `docker compose build`, then `docker compose up -d` (each confirmed).
5. Print next steps: web UI at http://localhost, ports 8084/443 for the robot,
   Windows Firewall allow on private networks, first start downloads the
   whisper model (~462 MB for small).

### 5. `docs/DEPLOYMENT-WINDOWS.md`

One-line pointer to `setup.bat` in the Steps section.

## Verification (limits stated)

- `bash -n setup.sh chipper/start.sh` syntax checks.
- The exact cmake+build recipe validated inside an `ubuntu:22.04` Docker
  container (proxy for a fresh Ubuntu machine); full `setup.sh` run is
  interactive/root and won't be executed here.
- `setup.bat` cannot be executed on this macOS box — careful review only; the
  user smoke-tests it on the Windows machine.

## Builder decisions (mine, correctable)

- Default model **small** on empty prompt input (user's stated target).
- Static whisper build for fresh setups (matches Docker; kills a class of
  runtime-linkage bugs). Kept `build_go` dir name because `start.sh` and the
  user's source.sh conventions reference it.
- setup.bat is advisory/guided, never silently installs.