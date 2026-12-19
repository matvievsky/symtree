---
name: symtree
description: "Map a Go codebase: symbols, signatures, stubs, call edges."
version: 0.2.0
author: Alexey Matvievsky (matvievsky), Hermes Agent
license: MIT
platforms: [linux, macos]
metadata:
  hermes:
    tags: [Go, AST, codebase, symbols, call-graph, delegation]
    related_skills: []
---

# Symtree Skill

symtree builds a per-package tree of a Go codebase — types, funcs and methods
with exact signatures (methods include their receiver), exported flags, build
tags, `file:line` locations, stub markers, and optionally statically resolvable
call edges — through read-only `go/ast` inspection. It never builds, runs, or
modifies the analyzed code, and the tool itself has zero module dependencies.

**Hard rule — before any reading:** never explore an unfamiliar Go repo with
`find`, `ls -R`, or bulk `.go` file reads. Run `symtree` first — it is the exact,
cheap first step. Models reach for grep and whole-file reads out of habit; resist
it.

## When to Use

- Before writing a delegation brief: pull exact signatures so the delegate
  WIRES existing helpers instead of re-implementing them.
- Before delegating a blind-write slice: grep the cache for the slice's target
  symbols — zero hits is the clean-slate check that the work is truly
  unwritten; any hits give `file:line` anchors for the brief.
- Duplication audits: "is X already implemented?" — query the tree, don't read
  whole files.
- Call graph questions: "what does X call", "who calls X" (with `-calls`).
- After context compaction: recover "what is written vs missing" from a cached
  tree instead of re-reading the repo.
- Don't use for: LOC/language statistics (use a codebase-inspection tool),
  non-Go code (go/ast only in v1), or dynamic behavior (reflection, plugins,
  generated code paths).

## Prerequisites

- Go toolchain (only `go build` needs it; symtree has no module dependencies).
- A checkout of the symtree repo.

## Install

1. Binary — from the repo checkout:
   `terminal(command="go build -o symtree ./cmd/symtree", workdir=<repo-checkout>)`
2. Skill — copy this `skills/symtree/` directory into the agent skills
   directory under its category subdirectory (e.g.
   `~/.hermes/skills/software-development/symtree/`) so the agent loads it.

## How to Run

```
symtree [flags] <repo-dir> > out/<project>.md
```

Flags:

- `-pkg <substr,substr>` — keep only packages whose relative dir path contains
  one of the substrings; keeps output brief-sized.
- `-calls` — resolve statically derivable outgoing call edges per
  func/method. Default off; without it the output is byte-identical to the
  historical format.
- `-mermaid` — emit the resolved call graph as a mermaid flowchart (implies
  `-calls`). Deterministic: sorted, deduped nodes and edges.
- `-callers` — emit a reverse call index, callee → sorted unique callers
  (implies `-calls`); the "what breaks if I change this" view.
- `-pkgs` — emit a package summary (symbol/type/stub counts), no signatures.
- `-with-tests` — include `_test.go` files (excluded by default).
- `-json` — machine-readable output.

Output modes are exclusive; when several are set the first of `-mermaid`,
`-callers`, `-pkgs`, `-json` wins, otherwise the markdown tree is emitted.

## Task → Command

Ready recipes per intent — reach for these instead of re-deriving flags:

- Understand project structure → `symtree .` (then `grep '^## ' out/proj.md`
  for the package inventory)
- Package map of a big repo → `symtree -pkgs .`
- Brief-sized slice for a delegate → `symtree -pkg internal/client .`
- What does X call / trace a flow → `symtree -calls -pkg <target> .`
- What breaks if I change X (reverse) → `symtree -callers .` then grep the
  callee; or `grep -n 'X\.Method' out/proj.md` on a cached tree
- Call graph as a diagram → `symtree -mermaid -pkg <target> .`
- Find unfinished work → `symtree . | grep STUB`
- One symbol's signature → `symtree -pkg <p> . | grep '<Symbol>'`

## Output Format

- The markdown header carries the root path, a generated timestamp, and a rough
  token-budget estimate (`~N tokens` or `~N.Nk tokens`, body bytes / 4) — check
  it before feeding a slice to a subagent.
- `## <pkg>` section per package, then `### types` and `### funcs/methods`.
- Symbol line: `signature` — `file:line` · exported marker · STUB marker.
  Method signatures include the receiver: `func (s *Store) Flush() error`.
- Call edges appear under the symbol as an indented line
  `    - calls: edge, edge` when `-calls` is on and edges exist.
- Edge shapes: `pkgpath.Func` for in-tree package-level calls (same-package
  included), `Type.Method` for same-package method calls with an inferable
  receiver. Sorted and deduplicated per symbol.
- Stub markers: `STUB:panic`, `STUB:nobod`, `STUB:unsupported-file`,
  `STUB:not-implemented`, `STUB:todo`, `STUB:todo-comment`.

## Call Graph (v1 limits)

- Resolved: same-package func calls; cross-package calls mapped through the
  root `go.mod`; method calls whose receiver type is inferable (the method's
  own receiver, a `var` declaration, a composite-literal assignment, or a
  parameter of concrete type).
- Skipped (no edge, by design): builtins, closures, interface-typed
  receivers, external packages, chained selectors, struct-field selectors.
  Absence of an edge does NOT mean the call does not exist.
- Interface dispatch is invisible: go/ast without go/types cannot tell which
  concrete type backs an interface value. Before trusting a missing edge in a
  refactor, recover implementations with `grep` on the type/method name or
  with gopls.
- `-pkg` and `-calls` combine: resolution covers every package of the module;
  the filter only narrows the rendered output.
- Reverse lookup: `-callers` emits a dedicated callee → callers index; on a
  cached tree, grep the `calls:` lines instead.

## Pitfalls

1. Package paths in the tree are relative directories (`internal/client`),
   not import paths. Fine for wiring; note it when import paths matter.
2. `_test.go` files are excluded by default — add `-with-tests` when test
   helpers matter.
3. Stub detection is heuristic. Error-literal markers match by PREFIX
   (case-insensitive, trimmed): a string containing "todo" mid-text is NOT a
   stub, but a function whose error starts with a marker is. Verify before
   concluding.
4. The tree is derived state: regenerate after every committed slice and never
   hand-edit it.
5. Keep output small — a full module runs to thousands of symbols. Generate
   per-package slices, or query a cached tree with grep/sed section reads
   instead of reading the whole file.
6. Stop signal: if the output exceeds ~300 lines, do NOT read it whole — rerun
   with `-pkg` for the subtree you need. A wall of lines burns context and hides
   the answer.

## Verification

- `symtree -calls` on a known module shows the expected edges (e.g. a cmd
  package calling an internal package's exported funcs).
- The same run without `-calls` contains zero `calls:` lines.
- Spot-check one symbol: its signature matches `go doc` output for that
  package.
