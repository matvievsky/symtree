---
name: symtree-harness
description: "Orchestration harness for multi-step code tasks: the coordinator slices work via symtree metadata, delegates to sterile subagents with Context Packs, and runs a two-stage review gate. Use when planning, implementing, or refactoring work that must be split across subagents (Hermes delegate_task, Claude Code subagents, OpenAI Codex)."
version: 0.1.1
author: Alexey Matvievsky (matvievsky), Hermes Agent
license: MIT
platforms: [linux, macos]
metadata:
  hermes:
    tags: [orchestration, delegation, subagents, planning, review]
    related_skills: [symtree]
---

# Symtree Harness

Orchestration procedure for strict subagent execution on code repositories. The
coordinator plans, slices, delegates, and reviews — it never implements.
The tool interface (every symtree flag, output format, limits) lives in one
place: the `symtree` skill (`skills/symtree/SKILL.md`) — the single source
of truth. This skill is process only: when, why, and in what order to call
symtree. Never restate flag semantics here; link to the symtree skill.
Wording stays language-agnostic: this skill never names a language's
toolchain; verification gates and stub-marker vocabulary come from the
target repo and the symtree skill, never hardcoded here.

## Roles

- **Coordinator (this session):** dispatcher living only at metadata level.
- **Worker subagents (`delegate_task`):** fresh sterile contexts, one
  self-contained Context Pack each, one compressed report back.
- **Reviewer subagent:** clean context, never the implementer.

## Coordinator Isolation (hard rules)

- Any task touching logic or >1 edit: no write/edit/patch calls, no
  `cat`/`read` of full sources, no implementation detail in the coordinator
  window.
- Plan and slice exclusively on symtree metadata: `-pkgs`, `-calls -pkg`,
  `-callers`, `-impl`, `-refs`; build briefs with `-def`.
- Code-level claims require the tree — whether you are answering a user's
  question or reporting a finding, with or without workers running. Before
  stating what the code does or contains, ground it in a symtree slice (unless
  the exact file/slice is already in the current uncompacted context). If not
  grounded, label the claim "doc-grounded, not verified against code" — never
  present contract/intended behavior as actual behavior, and never let package
  existence stand for implementation depth.
- Workers never receive coordinator chat history or planning skills — only
  the Context Pack below.
- Workers return ≤10 lines: changed files, symbols added/changed, test
  command result. Nothing else.
- The implementer never reviews its own work. The gate runs on symtree
  slices by the coordinator, or via a separate clean reviewer subagent.

## Measure Before Slicing

1. `symtree -warmup .` once per session, only if the task involves
   interfaces or refactoring (`-impl`/`-refs`); pure-AST tasks skip it.
2. Read the `~N tokens` budget line in the header of
   `symtree -calls -pkg <target> .` — that is the slice weight.
3. Per-subagent budget: ≤3,000 tokens of input code/signatures for local or
   small models (e.g. Qwen); ≤12,000 for cloud models.
4. Over budget → split further by subpackage or by independent branches of
   the call graph; `-callers` shows the coupling that forces the split.

## Contract-First & Blast Radius

Before touching an interface or public signature:

1. `symtree -impl <Iface> .` and `symtree -refs <Sym> .` — recover the full
   blast radius; interface dispatch is invisible to plain grep.
2. Contracts affected → task #1 changes ONLY the interface/types file.
3. Only after #1 lands: parallel subagents update implementations and call
   sites, one per disjoint file set.

## Stop-and-Split Triggers

Split the task further when any fires:

- The subtask title contains "and" — two tasks in disguise; split.
- Two parallel subagents would touch the same file — not parallel.
- Acceptance criteria exceed 3, or are not machine-checkable.
- The slice header shows ~N tokens above the model budget.
- A worker reports BLOCKED, or its diff touches files outside the brief.

## Context Pack Template (delegate_task prompt)

Pack exactly four blocks — nothing from your own history:

```
Objective & Constraints: <one atomic goal>. Invariants: <project rules,
e.g. no new dependencies / existing interfaces; do not touch files outside
<list>>.

Package Map:
<paste symtree -calls -pkg <pkg> . output — signatures only>

Exact Target Source:
<paste symtree -def <SymA,SymB> . output verbatim; for refactors add the
exact call-site lines from symtree -refs <Sym> .>

Verification & Output: run the repo's verification gates — exact commands
from the repo's own docs (AGENTS.md / Makefile / CI), filled in per repo
by the coordinator; never hardcoded here. Return ≤10 lines: changed files, symbols
added/changed, test result, per-item answers to the numbered verification
matrix, any STUB left. No prose, no history.
```

## Worker Brief Discipline (anti-loop)

Local workers can loop on recon instead of writing code. Prevent it in the
brief:

- Pre-load every needed signature (`symtree -def` output) into the pack —
  a worker that must search is a worker that will loop.
- First tool call is a code write: `write_file` for a brand-new file,
  targeted `edit`/`patch` for an existing one — never rewrite a whole file
  to change a few lines (that clobbers neighbouring functions/imports); no
  `search_files`/`read_file` beyond the exact anchors named in the brief.
- Feedback comes only from gate output (compiler/test errors on the build
  host), never from exploration.
- Name the pattern in the brief: "the urge for «one more check» is the
  loop — write the obvious implementation and flag the gap." A flagged gap
  costs nothing; a recon loop costs the slice. Flagging ≠ a TODO in code:
  write the obvious working implementation (Stage 2 rejects STUBs) and name
  the doubtful junction in the ≤10-line report — the coordinator dispatches
  a pinpoint follow-up task if it matters.
- Quantified budget: ≤5 reads for the whole task; after that,
  implement-and-flag. Test-writing workers may read the production file(s)
  under test to pin exact semantics — those reads count against the budget.
  A worker that exceeds it without flagging is a Stage-1 failure; one that
  exceeds it and flags it, with zero production files modified, is fine.
- Number every verification/smoke item in the brief and require the return
  to answer each item by number — per-item PASS/FAIL is what makes a worker
  report auditable, and it surfaces flagged gaps (e.g. "target not
  reproducible") with a substitute proof instead of silence.

## Two-Stage Review Gate (after every worker)

Stage 1 — Spec Compliance (was what was ordered done?):

- `git diff --stat` + `symtree -pkg <changed_pkg> .` vs the brief: no extra
  files, no foreign packages touched, all target symbols present.
- Fail → dispatch a fix subagent with the specific gap. Never fix inline.

Stage 2 — Code Quality & Invariants (was it done well?):

- `symtree -calls -pkg <changed_pkg> .` — no leftover STUB markers
  (marker vocabulary: see the symtree skill), no new cross-package dependencies.
- `symtree -def <ChangedSymbols> .` — targeted look at changed functions.
- The repo's verification gates (formatter, linter, tests — exact commands
  per the repo's docs) green.
- Re-run the brief's numbered verification matrix yourself before accepting
  — the worker's PASS is a claim, not evidence.
- Byte-identity comparisons must strip time-varying header lines first
  (a generation-timestamp line differs between runs seconds apart, so a raw
  md5 across different moments is meaningless): diff or hash with the
  timestamp line removed (e.g. `grep -v _generated` on symtree output), or
  run both binaries back-to-back within the same second.
- When a diff changes the SOURCE of a rendered value (raw argument →
  resolved/canonical name), identity on the common path does not prove the
  output contract: test the divergence case (qualified/normalized input)
  explicitly.
- Fail → fix subagent or fresh reviewer; re-run both stages. No self-review.

**Reviewer subagent output contract.** When the gate runs as a separate reviewer
subagent rather than inline, require a structured return, not prose:
`verdict` (accept / accept-with-notes / reject); `findings` ranked by severity
(blocker/major/minor/nit), each as `file:line` + one line of substance; for
spec/contract-compliance reviews also `contract_gaps` and `open_questions`
(items needing an owner/architect decision). A verdict with no located,
severity-ranked findings is not actionable — reject it and re-dispatch rather
than summarizing it for the owner.

## Coverage-Gap Sizing

When the goal is a coverage threshold (total or per-package), measure which
packages can actually move the total before slicing work:

1. `go test -covermode=atomic -coverprofile=/tmp/cov.out ./<ci-scope>...`
   — use the CI job's exact scope, not `./...` (dev tools and fixtures often
   sit outside it and dilute the picture).
2. Statement-weighted share per package from the profile (lines are
   `file:range numStmt count`): sum `numStmt` per package with awk — a
   package at 0% with a small statement share cannot deliver a big total
   jump; the biggest uncovered statement blocks are the real levers.
3. Compute the ceiling before promising a threshold: if the uncovered
   packages alone exceed the gap, the target is unreachable without covering
   them — say so in the plan instead of discovering it mid-slice.
4. New testdata .go files must be verified not to leak into repo scans (a
   scanner that walks a directory the analyzer skips changes the
   byte-identity baseline). Check: the scan output contains no testdata path.

## Loop

Plan → measure → dispatch one worker → gate → next. Sequential unless file
sets are disjoint. After each accepted task, regenerate the symtree slice
for the next one — the tree is derived state, never stale.

## Response Checkpoint

Before answering a user or reporting a finding: every code-level claim is
grounded in a symtree slice (or already in the current uncompacted context);
otherwise label it "doc-grounded, not verified against code".