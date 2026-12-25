# docs/changes — workflow audit trail

One set of records per change, following `../WORKFLOW.md` (autonomous loop with
routing, budgets, and resumption):

- `<slug>.md` — Gate 1 architect proposal: front-matter state (`status`,
  `loop_target`, `iteration`, `budgets`), AC table, iteration log, and the Gate 5
  release section. **This file is the source of truth for resuming a change.**
- `<slug>-e2e.md` — Gate 3 report, appended per iteration (AC ledger + verdict).
- `<slug>-review.md` — Gate 4 review, appended per iteration (findings with
  severity, `file:line`, routing target g1/g2, `stuck` flag).

Slug format: `NNN-short-title` (next sequence number, kebab-case). Oversized
requests are rejected at Gate 1 and split into an ordered chain of sub-tasks
`NNN-a`, `NNN-b`, … linked via `parent:`/`children:` front-matter; each child
runs the full pipeline independently.

Statuses: `proposed → approved → in_progress → verifying → reviewed → releasing
→ done`, with `rework` (loop_target g1|g2), `decomposed` (oversized, split into
children), and `escalated` (budget/blocker) as loop states.

Do not commit robot credentials, tokens, or session certs here.