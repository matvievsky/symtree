---
name: symtree-harness
description: "Orchestration harness for multi-step Go tasks: the coordinator slices work via symtree metadata, delegates to sterile subagents with Context Packs, and runs a two-stage review gate. Use when planning, implementing, or refactoring work that must be split across subagents (Hermes delegate_task, Claude Code subagents, OpenAI Codex)."
version: 0.1.0
author: Alexey Matvievsky (matvievsky), Hermes Agent
license: MIT
platforms: [linux, macos]
metadata:
  hermes:
    tags: [Go, orchestration, delegation, subagents, planning, review]
    related_skills: [symtree]
---

# Symtree Harness

Orchestration procedure for strict subagent execution on Go repos. The
coordinator plans, slices, delegates, and reviews — it never implements.
The tool interface (every symtree flag, output format, limits) lives in one
place: the `symtree` skill (`skills/symtree/SKILL.md`) — the single source
of truth. This skill is process only: when, why, and in what order to call
symtree. Never restate flag semantics here; link to the symtree skill.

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
  stating what Go code does or contains, ground it in a symtree slice (unless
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
3. Only after #1 lands: implementations and call sites update in disjoint
   slices, dispatched one at a time (owner rule: strictly sequential,
   never parallel subagents).
4. Verify every prescribed edit's precondition from metadata before
   dispatch (`symtree -def <Type>` shows where a type is still declared):
   an alias/unification step whose old declaration survives elsewhere
   fails the build — a wrong brief, not a faulty worker.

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
e.g. stdlib only / existing interfaces; do not touch files outside
<list>>.

Package Map:
<paste symtree -calls -pkg <pkg> . output — signatures only>

Exact Target Source:
<paste symtree -def <SymA,SymB> . output verbatim; for refactors add the
exact call-site lines from symtree -refs <Sym> .>

Verification & Output: run `go test -race ./... && make fmt vet` (or the
repo's focused command); `make fmt` must be idempotent — after the final
commit `git status` shows no reformatting. Return ≤10 lines: changed
files, symbols added/changed, test result, any STUB left. No prose, no
history.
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
  implement-and-flag.

## Two-Stage Review Gate (after every worker)

Stage 1 — Spec Compliance (was what was ordered done?):

- `git diff --stat` + `symtree -pkg <changed_pkg> .` vs the brief: no extra
  files, no foreign packages touched, all target symbols present.
- Fail → dispatch a fix subagent with the specific gap. Never fix inline.

Stage 2 — Code Quality & Invariants (was it done well?):

- `symtree -calls -pkg <changed_pkg> .` — no leftover STUB markers
  (panic/todo/nobod), no new cross-package dependencies.
- `symtree -def <ChangedSymbols> .` — targeted look at changed functions.
- `go test -race ./...` and `make fmt vet` green; `make fmt` idempotent —
  a worker that ran vet but not fmt ships unformatted code.
- Zero panic-based error paths: the convention returns errors, never
  panics — symtree's own detector marks `panic()` as STUB.
- Output-preserving refactor: golden tests alone are not evidence. Before
  the first commit, fingerprint every output mode (md5 per mode on a
  fixed fixture) plus the binary hash; after the slice, rebuild and
  compare mode-by-mode, normalizing volatile fields like timestamps.
- Worker deviations from the brief are adjudicated, never absorbed: a
  sound one (e.g. tests moved into a lower package cannot import the old
  one — import cycle — so fixtures get rebuilt by hand) is accepted with
  the reason recorded; an unexplained one fails Stage 1.
- Fail → fix subagent or fresh reviewer; re-run both stages. No self-review.

**Reviewer subagent output contract.** When the gate runs as a separate reviewer
subagent rather than inline, require a structured return, not prose:
`verdict` (accept / accept-with-notes / reject); `findings` ranked by severity
(blocker/major/minor/nit), each as `file:line` + one line of substance; for
spec/contract-compliance reviews also `contract_gaps` and `open_questions`
(items needing an owner/architect decision). A verdict with no located,
severity-ranked findings is not actionable — reject it and re-dispatch rather
than summarizing it for the owner.

## Loop

Plan → measure → dispatch one worker → gate → next. Strictly sequential —
one subagent at a time even when file sets are disjoint (owner rule);
disjointness guides slicing, never parallelism. After each accepted task,
regenerate the symtree slice for the next one — the tree is derived state,
never stale.

## Response Checkpoint

Before answering a user or reporting a finding: every code-level claim is
grounded in a symtree slice (or already in the current uncompacted context);
otherwise label it "doc-grounded, not verified against code".