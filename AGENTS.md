# AGENTS.md — wire-pod

Guidance for AI coding agents working in this repository.

## What this is

`wire-pod` is server software for the Anki/Digital Dream Labs **Vector** robot. It replaces the stock cloud stack so voice commands work with Vector 1.0/2.0 robots without DDL's servers. It is built on top of DDL's open-sourced `chipper` code.

The runtime "server" is called **chipper** (a legacy name from the original Anki codebase — it does not mean Coqui chipper; Coqui is only one optional STT backend). The Go module lives in `chipper/` with module path `github.com/kercre123/wire-pod/chipper`.

## Repository layout

- `chipper/` — the main Go program (module: `github.com/kercre123/wire-pod/chipper`)
  - `cmd/` — build entrypoints, one per STT backend:
    - `coqui` (default/fallback), `vosk`, `leopard`, `experimental/whisper`, `experimental/whisper.cpp`, `experimental/rhino`, `experimental/houndify`, `vocabdump`, `voicedrive`
  - `pkg/wirepod/` — feature packages: `assistant`, `stt`, `ttr` (text-to-request), `setup`, `preqs`, `memoryverse`, `reminders`, `localization`, `news`, `sdkapp`, `speechrate`, `config-ws`
  - `pkg/servers/` — HTTP/WS servers (`chipper` server with intent/knowledge-graph handling, `jdocs`, `token`)
  - `pkg/botconn/` — connection to the robot's web socket endpoint
  - `plugins/` — Lua plugins (embed Lua via gopher-lua); see `sdkTest`, `whatdate` as examples
  - `webroot/` — static assets for the local web UI
  - `start.sh` — dev/run entrypoint; picks the STT backend from `STT_SERVICE` in `source.sh` (created by `setup.sh`) and `goenv.sh`
- `whisper-go-bindings/` — Go bindings for whisper.cpp (a `replace` directive in `chipper/go.mod` points here)
- `vector-cloud/` — local stand-in for DDL's cloud services
- `docker/`, `dockerfile`, `compose.yaml` — Docker deployment (entrypoint symlinks state dirs into `/data`)
- `setup.sh` / `setup.bat` — installs OS deps, downloads Go, builds the `chipper` binary for a chosen STT backend
- `GO_VERSION` — pinned Go version used by setup/docker (keep in sync when changing)
- `docs/` — deployment and feature notes (e.g. `DEPLOYMENT-WINDOWS.md`, `voice-commands.md`, `MEMORY-VERSE.md`)

## Build & run

- Setup first: `./setup.sh` (Linux/macOS) or `setup.bat` (Windows). It detects the distro, installs deps, prompts for STT backend, writes `chipper/source.sh`, and compiles `chipper`.
- Run in dev: `cd chipper && sudo ./start.sh` (reads `source.sh`; `sudo` is required because it talks to robot hardware/AVDs).
- The STT backend is selected via `STT_SERVICE` (`coqui`, `vosk`, `leopard`, `whisper`, `whisper.cpp`, `rhino`, `houndify`) in `chipper/source.sh`.
- Go build tags matter:
  - `nolibopusfile` — always used (see setup.sh/start.sh)
  - `inbuiltble` — added when `USE_INBUILT_BLE=true` (Bluetooth BLE support compiled in)
  - Some backends need CGO env vars (`vosk` needs `VOSK_DIR`; `whisper.cpp` needs whisper.cpp build paths). Copy the env blocks from `chipper/start.sh` or the matching block in `setup.sh`.
- Quick sanity check after changes: `cd chipper && go build ./...` with the relevant tags, e.g.
  `go build -tags nolibopusfile ./cmd/leopard/main.go`

## Tests & verification

- There is effectively **no test suite** — upstream deliberately keeps the code minimally invasive and does not want tests bolted on. Verify changes by building and, if you have a Vector robot, testing against it.
- Do not add heavy test scaffolding or large comment blocks; keep diffs small and focused.

## Change workflow (mandatory for agent-driven changes)

All changes follow the autonomous five-gate loop in `docs/WORKFLOW.md`:
**architect (proposal + acceptance criteria) → developer → independent E2E test
→ independent code review → versioned release/build**. Concerns route back to the
*correct* gate per the severity-routing table (code/test issue → developer;
design-invalidating concern → architect) and the loop runs autonomously until
acceptance criteria are met, a budget is exhausted, or the final tag-approval
boundary is reached. Each gate has a skill under `.agents/skills/`
(`architect`, `e2e-tester`, `code-reviewer`, `release-manager`); state and audit
trail live in `docs/changes/<slug>.md` (front-matter `status`/`loop_target`), so
any session can resume a killed run. Gates 3 and 4 always run in fresh agent
sessions.

## Contribution guidelines (upstream rules)

- Test with a real robot before submitting, if possible.
- Be minimally invasive: no big overhauls, no filling code with tests/comments.
- PR descriptions: concise — briefly describe old behavior, then new behavior.
- Big UI/feature changes belong in forks, not PRs.

## Gotchas

- `chipper/go.mod` has a `replace` for `github.com/kercre123/whisper.cpp/bindings/go` → `../whisper-go-bindings`. Keep edits to whisper bindings in that sibling module.
- The companion repo **WirePod** (`../WirePod`, sibling checkout) packages installers (APK, DMG, EXE, DEB) around this code. Its `go.mod` has `replace github.com/kercre123/wire-pod/chipper => ../wire-pod/chipper`. Both repos must sit side by side (`<parent>/wire-pod` and `<parent>/WirePod`) for those builds to work.
- The commit SHA is injected at build time via ldflags into `pkg/vars.CommitSHA`; preserve that when touching build scripts.
- Ports/services: the chipper server exposes HTTP/WS endpoints used by the robot and local tooling; check `pkg/servers` before changing anything network-facing (recent work involved port 8084 and mDNS publishing — see `docker/mdns-publish.py`).
- Go version is pinned in `GO_VERSION` and in the dockerfile (`golang:1.27.4-bookworm`); CI (`​.github/workflows/docker-publish.yml`) publishes Docker images on release.