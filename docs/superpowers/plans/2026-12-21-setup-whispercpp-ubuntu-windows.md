# Setup whisper.cpp (Ubuntu) + Windows bootstrap Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A fresh checkout produces a working wire-pod with whisper.cpp small STT via `./setup.sh` + `chipper/start.sh` on Ubuntu, and via a guided Docker/WSL bootstrap (`setup.bat`) on Windows.

**Architecture:** Fix the stale whisper.cpp branches in `setup.sh`/`start.sh` to mirror the proven Docker build recipe (static libs, current `build_go/src` + `build_go/ggml/src` layout); add an advisory-only `setup.bat` that walks Windows users through Docker Desktop/WSL2.

**Tech Stack:** bash, cmd batch, cmake, whisper.cpp (pinned `7fd6fa809749078aa00edf945e959c898f2bd1af`), Go 1.27 cgo.

**Spec:** `docs/superpowers/specs/2026-12-21-setup-whispercpp-ubuntu-windows-design.md`

## Global Constraints

- Whisper.cpp clone: `https://github.com/ggml-org/whisper.cpp.git`, pinned commit `7fd6fa809749078aa00edf945e959c898f2bd1af`.
- Build dir name stays `build_go` (existing `start.sh`/source.sh conventions reference it).
- Static build: `-DBUILD_SHARED_LIBS=OFF -DGGML_OPENMP=OFF -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_EXAMPLES=OFF -DCMAKE_BUILD_TYPE=Release`.
- aarch64 adds `-DGGML_NATIVE=OFF -DGGML_CPU_ARM_ARCH=armv8.2-a+dotprod+i8mm` (copy Dockerfile:139-146).
- `setup.bat` never installs or runs anything without an explicit y/n prompt.
- No changes to the running macOS dev environment's existing layout.

## Review Focus

- Empty input at the model prompt must select **small**, not loop forever (Task 1).
- Invalid model name still rejected and re-prompted (Task 1).
- Fresh-checkout link failure: chipper must link against `build_go/src`/`build_go/ggml/src`, the only two lib dirs the static build produces (Tasks 1–2, container-verified).
- `setup.bat` run from a directory that isn't the repo root must fail with a clear message, not a confusing docker error (Task 3).
- `setup.bat` with Docker missing must not proceed to `docker compose build` (Task 3).

---

### Task 1: whisper.cpp asset branch of setup.sh

**Files:**
- Modify: `setup.sh` (~lines 193–233, the `elif [[ ${sttService} == "whisper" ]]` branch)

**Interfaces:**
- Consumes: nothing.
- Produces: `./whisper.cpp/build_go/src/libwhisper.a`, `./whisper.cpp/build_go/ggml/src/libggml*.a`, model at `./whisper.cpp/models/ggml-small.bin`, `chipper/source.sh` lines `STT_SERVICE=whisper.cpp` and `WHISPER_MODEL=small` (name depends on input).

- [ ] **Step 1: Update the clone** — replace `git clone https://github.com/ggerganov/whisper.cpp.git .` with `git clone https://github.com/ggml-org/whisper.cpp.git .`; keep the `git checkout 7fd6fa80…` line.

- [ ] **Step 2: Fix the model prompt** — replace `whichWhisperModel` so empty input selects `small` instead of recursing:

```bash
function whichWhisperModel() {
    availableModels="tiny, base, small, medium, large-v3, large-v3-q5_0"
    echo
    echo "Which Whisper model would you like to use?"
    echo "Options: $availableModels"
    echo '(small is recommended)'
    echo
    read -p "Enter preferred model [small]: " whispermodel
    if [[ ! -n ${whispermodel} ]]; then
        whispermodel="small"
    fi
    if [[ ! ${availableModels} == *"${whispermodel}"* ]]; then
        echo
        echo "Invalid model."
        whichWhisperModel
    fi
}
```

- [ ] **Step 3: Fix the build** — replace `rm -rf build_go` + bare `cmake -B build_go -DCMAKE_POSITION_INDEPENDENT_CODE=ON` + `cmake --build build_go --config Release` with the Docker recipe (Dockerfile:141-148): set `GGML_ARCH_FLAGS` on aarch64 exactly as the Dockerfile does, then

```bash
rm -rf build_go
cmake -B build_go -DCMAKE_BUILD_TYPE=Release -DBUILD_SHARED_LIBS=OFF -DGGML_OPENMP=OFF -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_EXAMPLES=OFF ${GGML_ARCH_FLAGS}
cmake --build build_go --config Release -j"$(nproc)"
```

Note: `GGML_ARCH_FLAGS` uses `${ARCH}` (`aarch64`) which setup.sh already computes at the top; Dockerfile keys off GOARCH arm64 — same thing.

- [ ] **Step 4: Syntax check** — Run: `bash -n setup.sh` Expected: no output, exit 0.

- [ ] **Step 5: Container-verify the recipe** — Run the exact cmake+build commands from Steps 1/3 inside `docker run --rm -v "$PWD:/src" -w /src ubuntu:22.04 bash -c 'apt update -y && apt install -y git cmake g++ && <commands>'` (this also validates on x86_64). Expected: build completes; `ls whisper.cpp/build_go/src/libwhisper.a whisper.cpp/build_go/ggml/src/libggml.a` succeeds. If docker is unavailable, state that in the commit message and rely on Step 4.

- [ ] **Step 6: Commit** — `git add setup.sh docs/superpowers/specs/... && git commit -m "fix: setup.sh whisper.cpp branch matches current build layout (static, small default)"` (include the spec doc in this or Task 5's commit).

---

### Task 2: chipper binary build branch of setup.sh

**Files:**
- Modify: `setup.sh` (~lines 550–558, `elif [[ ${STT_SERVICE} == "whisper.cpp" ]]` build branch; runs with cwd=`chipper/`)

**Interfaces:**
- Consumes: Task 1's `build_go` layout at repo-root `../whisper.cpp`.
- Produces: a linked `chipper` binary; nothing downstream.

- [ ] **Step 1: Replace the CGO env block** with paths for the static build (cwd is `chipper/`, so whisper.cpp is `../whisper.cpp`):

```bash
export CGO_ENABLED=1
export C_INCLUDE_PATH="../whisper.cpp:../whisper.cpp/include:../whisper.cpp/ggml/include"
export CGO_CFLAGS="-I../whisper.cpp -I../whisper.cpp/include -I../whisper.cpp/ggml/include"
export CGO_LDFLAGS="-L$(pwd)/../whisper.cpp/build_go -L$(pwd)/../whisper.cpp/build_go/src -L$(pwd)/../whisper.cpp/build_go/ggml/src"
```

Drop the now-pointless `LIBRARY_PATH`/`LD_LIBRARY_PATH` exports (static libs). Keep the `${GO} build -tags $GOTAGS ...` line unchanged.

- [ ] **Step 2: Syntax check** — Run: `bash -n setup.sh` Expected: exit 0.

- [ ] **Step 3: Commit** — `git commit -m "fix: setup.sh chipper build links whisper.cpp static build_go layout"`

---

### Task 3: start.sh whisper.cpp runtime branch + setup.bat

**Files:**
- Modify: `chipper/start.sh` (the two `STT_SERVICE == "whisper.cpp"` blocks)
- Create: `setup.bat` (repo root)

**Interfaces:**
- Consumes: Task 1/2 layout (`../whisper.cpp/build_go/{src,ggml/src}`, static).
- Produces: `setup.bat` runnable by double-click/cmd from the repo root.

- [ ] **Step 1: Fix both start.sh whisper.cpp blocks** — in each (the `./chipper` branch and the `go run` branch) set:

```bash
export C_INCLUDE_PATH="../whisper.cpp:../whisper.cpp/include:../whisper.cpp/ggml/include"
export CGO_CFLAGS="-I../whisper.cpp -I../whisper.cpp/include -I../whisper.cpp/ggml/include"
export CGO_LDFLAGS="-L$(pwd)/../whisper.cpp/build_go -L$(pwd)/../whisper.cpp/build_go/src -L$(pwd)/../whisper.cpp/build_go/ggml/src"
```

Keep existing `LD_LIBRARY_PATH`/rpath lines (harmless with static libs; the user's live dev env relies on this file).

- [ ] **Step 2: Syntax check both** — Run: `bash -n setup.sh && bash -n chipper/start.sh` Expected: exit 0.

- [ ] **Step 3: Write `setup.bat`** — cmd batch, `@echo off`, guided and advisory-only. Required behavior, in order (each mutating step prompts `Continue? [y/N]` first):
  1. Verify cwd looks like the wire-pod repo root (`compose.yaml` + `chipper/` exist) else print "Run this from the wire-pod repository root" and `exit /b 1`.
  2. Check `git --version`, `docker version`, `wsl --status` (each with `where`/errorlevel guards); print what's missing and what it means (cite docs/DEPLOYMENT-WINDOWS.md).
  3. If docker missing: offer to run `winget install -e --id Docker.DockerDesktop` after y/n prompt, then instruct the user to complete Docker Desktop setup with the WSL2 backend and re-run; `exit /b 0`.
  4. Remind to edit `TZ` in `compose.yaml`; open it in notepad on confirmation (`start compose.yaml`).
  5. Run `docker compose build`, abort on errorlevel, then prompt and run `docker compose up -d`.
  6. Print next steps: web UI http://localhost, robot needs 8084/443 through Windows Firewall (private networks), first start downloads the ~462 MB small model.

- [ ] **Step 4: Review pass** — re-read setup.bat for cmd pitfalls: `%ERRORLEVEL%` checks after every external call, no unicode, paths quoted, `exit /b` not `exit`. (Cannot execute on macOS; note this in the commit.)

- [ ] **Step 5: Commit** — `git commit -m "feat: guided Windows bootstrap (setup.bat); fix start.sh whisper.cpp CGO paths"`

---

### Task 4: Docs pointer + final verification

**Files:**
- Modify: `docs/DEPLOYMENT-WINDOWS.md` (§2 Steps)

- [ ] **Step 1:** Add one line under the Windows steps: `setup.bat` in the repo root walks through this guide interactively (checks Docker/WSL, builds, starts).
- [ ] **Step 2:** Re-run `bash -n setup.sh chipper/start.sh`; re-run the Task 1 Step 5 container check only if setup.sh cmake flags changed since.
- [ ] **Step 3: Commit** — `git commit -m "docs: point Windows deployment guide at setup.bat"`