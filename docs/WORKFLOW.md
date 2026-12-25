# wire-pod multi-agent change workflow

An autonomous, self-healing delivery pipeline. Every change loops through gates
until its **deliverable acceptance criteria** are met. Concerns found at any gate
route the change back to the correct upstream gate — not just the one before it —
and the loop keeps running without human intervention until the change converges,
the budget is exhausted, or a hard escalation fires.

```
                        ┌──────────────────────────────────────────────┐
                        │            AUTONOMOUS LOOP (per change)      │
                        │                                              │
 ┌───────────────┐      ▼      ┌──────────────┐      ┌──────────────┐  │      ┌──────────────┐
 │ G1 ARCHITECT  │───────────▶│ G2 DEVELOPER  │────▶│ G3 E2E TESTER │─────▶  │ G4 CODE REVIEW │
 │ proposal+ACs  │            │ implement fix │      │ prove safe   │       │ 5 lenses       │
 └───────────────┘            └──────────────┘      └──────────────┘       └──────┬───────┬──┘
        ▲                     ▲            ▲                                       │       │
        │  design-level       │  code/test │  FAIL (test broken)                   │       │ APPROVED
        │  concern (escalate) │  level     ◀┴──────────────────────────────────────┘       │ + ACs met
        │                    │      FAIL (runtime broken)                                 ▼
        │                    └────────────────────────────────────────────────  ┌──────────────────┐
        └──────────────────────────────────────────────────────────────────────│ G5 RELEASE        │
                                       BLOCKER/MAJOR concern                    │ version + build  │
                                       (concurrency/security/design drift)      └────────┬─────────┘
                                                                                          │
                                                                          ACs met + approval → DONE
```

**Routing rule (concern severity → loop target):**

| Concern found at | Route back to | Reasoning |
|---|---|---|
| G3 E2E: compile/vet failure, flaky/broken test | **G2 Developer** | implementation or test defect |
| G3 E2E: runtime behavior wrong but code matches design | **G2 Developer** | fix forward |
| G3 E2E: behavior "wrong" because the *design* is wrong | **G1 Architect** | design defect — re-propose |
| G4 Review: nit/minor (clean code, style) | **G2 Developer** | local fix, then re-run G3+G4 |
| G4 Review: major concurrency/security/best-practice issue | **G2 Developer**, flag for G1 if the fix changes the design | fix, re-verify |
| G4 Review: blocker that invalidates the approved design | **G1 Architect** | design rejected — new proposal, re-approve, restart loop from G2 |
| G4 Review: upstream-fit violation (not minimally invasive) | **G1 Architect** | scope/design question, not a patch question |
| G5 Release: gates not actually passed / version conflict | **halt + escalate** | process integrity failure |

**Scope rule (Gate 1 pre-check):** a request that exceeds the architect's scope
thresholds is **rejected and decomposed**, never approved as one change. The
architect returns an ordered chain of small sub-tasks (`NNN-a`, `NNN-b`, …), each
with its own ACs, and each enters this loop independently. See Gate 1 and the
architect skill for thresholds.

## Convergence rules (how autonomy stays safe)

The loop is autonomous, but bounded and auditable:

1. **Deliverable = acceptance criteria, not "it compiles".** Gate 1 writes
   measurable ACs into the proposal. The change is DONE only when every AC has
   evidence (G3 report references + G4 APPROVED) — checked mechanically at G5.
2. **Fresh-session isolation.** G3 and G4 always run in a fresh agent session
   (new pi conversation / subagent) with only: the proposal, the diff, and prior
   gate artifacts. The implementer's reasoning never contaminates them.
3. **Per-iteration artifacts.** Every loop iteration appends to the change
   record: iteration number, gate, verdict, findings, what changed since last
   iteration. Full history = audit trail.
4. **Budgets (per change):**
   - Max **5 iterations** of the G2→G3→G4 loop before escalation.
   - Max **2 escalations to G1** (re-design) before escalation to user.
   - A finding re-raised after 2 fix attempts is automatically an escalation —
     no infinite fix/re-review ping-pong.
5. **Escalation = pause with a precise question.** When a budget is exhausted or
   a hard blocker recurs, the orchestrator stops and presents: what failed, how
   many attempts, the exact disagreement/blocker, and 2–3 proposed paths. The
   user answers once; the loop resumes from the routed gate.
6. **No gate may be satisfied by weakening it.** A tester may not relax an AC to
   get a PASS; a reviewer may not downgrade a blocker to ship. Downgrading a
   finding's severity requires writing a justification line in the review record.
7. **Idempotent resume.** State lives in `docs/changes/<slug>.md` (front-matter
   `status:` + iteration log). Any session can pick up where the last died by
   reading that file — the pipeline is crash-safe.

## State machine

```
status: proposed → approved → in_progress → verifying → reviewed
        → releasing → done
        ↺ any state → rework (with loop_target: g1|g2) → ...        
        proposed → decomposed (oversized: split into child tasks NNN-a/b/c)
        any state → escalated (budget/blocker) → [user input] → resumes
```

- `status: decomposed` is terminal for the parent: it is never implemented as one
  change. Its children each run this same pipeline as independent changes with
  `parent:` set; a child may be decomposed once more within its own redesign
  budget. Parent is `done` when all children are `done`.
- `loop_target: g1` → architect rewrites proposal + ACs, user re-approves **only
  for the first approval of a change**; re-approvals within an autonomous run are
  recorded as `auto-approved (scope unchanged)` unless the redesign changes
  user-visible behavior, ports, persisted state, or versioning — those always
  require explicit user sign-off.
- `loop_target: g2` → fully autonomous, no user input.

## The gates

### Gate 1 — Architect consultation (runs once per design, re-runs on design escalation)

0. **Scope assessment first.** Score the request against the architect's scope
   thresholds (files, packages, backends, dependencies, robot-facing surface,
   diff size, bundled independent concerns). Any breach ⇒ reject with a
   decomposition plan (ordered small sub-tasks, each independently verifiable)
   instead of a proposal. This keeps G2–G4 diffs small enough to review and test
   end-to-end.
1. Produce a change proposal: what/why, packages & files affected, STT backends
   and build tags touched, robot-connection impact, alternatives considered.
2. **Write measurable acceptance criteria** (the deliverable): e.g. "voice
   command X produces action Y within 2s in E2E run", "no new goroutines leak on
   100 reconnect cycles", "reviewer finds zero blockers/majors". ACs must be
   verifiable by G3/G4 artifacts alone.
3. First approval of a change requires the user. Re-approvals follow the rule
   above (autonomous if scope unchanged; explicit if behavior/port/state/version
   surface changes).

Role skill: `.agents/skills/architect/`.
Artifact: `docs/changes/<slug>.md` — proposal + ACs + iteration log.

### Gate 2 — Implementation / rework (autonomous)

- On first pass: implement the approved design only. Minimally invasive per
  upstream rules (AGENTS.md): no test scaffolding, no comment bloat, no overhauls.
  Respect build tags (`nolibopusfile`, `inbuiltble`), CGO env blocks for vosk /
  whisper.cpp, and the `whisper-go-bindings` replace directive.
- On rework: read the routing gate's findings verbatim, fix **only what was
  found** (plus anything strictly required to fix it), then update the iteration
  log with `fixed: <finding ids>`. No drive-by changes during rework — reviewers
  will flag them as upstream-fit violations.
- After every G2 pass, run a local self-check before handing off:
  `go build ./... && go vet ./...` with relevant tags. Do not hand a change to
  G3 that doesn't compile.

### Gate 3 — End-to-end testing (independent agent, autonomous)

Fresh session. Verifies the deliverable and that nothing else broke:

1. Build sanity: `cd chipper && go build ./...` (+ `go vet`) with relevant tags
   for every affected STT backend.
2. Runtime E2E: start chipper against robot/simulator/`vector-cloud`, exercise
   every AC that involves behavior, capture logs and evidence.
3. Regression sweep: untouched subsystems still work (web UI, mDNS, intents).
4. **AC ledger:** map each acceptance criterion → evidence or FAIL. The verdict
   is `PASS` only if all behavioral ACs have evidence.

Role skill: `.agents/skills/e2e-tester/`.
Artifact: `docs/changes/<slug>-e2e.md` (append per iteration; verdict per run).
Routing on FAIL: per the routing table above (test defect → G2, design defect → G1).

### Gate 4 — Code review (independent agent, autonomous)

Fresh session. Reviews the full diff through five lenses: clean code,
multi-threading/concurrency, security, Go best practices, upstream-fit
(detailed checklist in `.agents/skills/code-reviewer/`).

Every finding gets: severity (blocker/major/minor/nit), lens, `file:line`, and a
**routing target** (g1 or g2) per the routing table. Verdict:

- `APPROVED` — zero blockers/majors, **and** all ACs evidenced by G3 → proceed
  to G5.
- `CHANGES REQUESTED` — list findings with routing targets; loop restarts at
  the earliest required gate.

Reference systems: sashiko-dev/sashiko (multi-stage patch verification),
VoltAgent/awesome-claude-code-subagents, project-codeguard (CoSAI) rules.
Artifact: `docs/changes/<slug>-review.md` (append per iteration).

### Gate 5 — CI/CD & release management (autonomous up to the approval boundary)

1. **Mechanical deliverable check:** all ACs evidenced, latest G3 = PASS,
   latest G4 = APPROVED, iteration log consistent. Any mismatch → halt + escalate.
2. **Version bump** per SemVer 2.0.0 (`.agents/skills/release-manager/`):
   MAJOR (breaking robot API/config/persisted state), MINOR (compatible feature),
   PATCH (fix). Cross-repo changes keep wire-pod ↔ WirePod versions paired.
3. **CI plan:** which existing pipeline runs — `docker-publish.yml`,
   `WirePod/.github/workflows/release.yml`, `android/build.sh`, `createdeb.sh`.
4. **Build + verify artifacts** locally where feasible; record sizes/hashes.
5. **Approval boundary (the only mandatory human step):** present version,
   rationale, artifacts, and exact tag commands. Tag/push only on explicit user
   approval. Everything before this step is autonomous.

## Change records & resumption

- Records: `docs/changes/<slug>.md` (+ `-e2e.md`, `-review.md`), slug
  `NNN-short-title` (children: `NNN-a`, `NNN-b`, …). Never commit secrets/certs here.
- The proposal file carries front-matter:

  ```yaml
  ---
  status: proposed|approved|in_progress|verifying|reviewed|releasing|done|escalated|decomposed
  loop_target: null|g1|g2
  iteration: 0
  budgets: {loop_max: 5, redesign_max: 2}
  parent: null        # set on decomposed sub-tasks
  children: []        # set when a change was decomposed
  ---
  ```

- **Resume protocol:** any agent picking up a change reads this file first and
  continues from `status`/`loop_target`. A killed session never loses progress.

## Running the loop in pi

- Skills: `/skill:architect <change>`, `/skill:e2e-tester <slug>`,
  `/skill:code-reviewer <slug>`, `/skill:release-manager <slug>`.
- G3/G4 run as fresh sessions (new pi conversation or subagent invocation) —
  never in the implementer's context.
- Orchestration is manual-by-default: run gates in order, append iteration log,
  re-route per the table. For fully hands-off runs, the user may approve a
  "run until escalated or done" mode at Gate 1; the orchestrator then cycles
  G2→G3→G4 autonomously within budget and stops only at: DONE, escalation, or
  the G5 approval boundary.

## Quick checklist (paste into change records)

```
[ ] G1: proposal + measurable ACs written; first approval obtained
[ ] G2: diff minimal; compiles + vets clean with relevant tags
[ ] G3: every behavioral AC has evidence; regression sweep clean; verdict PASS
[ ] G4: zero blockers/majors; APPROVED; findings routed & closed
[ ] Loop: iteration log complete; budgets respected; no unjustified downgrades
[ ] G5: deliverable check passed; semver rationale cited; artifacts built;
        tag pushed only after explicit user approval
```