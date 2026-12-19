---
name: symtree
description: "Map a Go codebase: symbols, signatures, stubs, call edges."
version: 0.1.0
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
- `-with-tests` — include `_test.go` files (excluded by default).
- `-json` — machine-readable output.

## Quick Reference

- Full tree: `symtree <repo> > out/proj.md`
- Package list first (big repos): `grep '^## ' out/proj.md` — inventory the
  packages before slicing. A full-module tree runs to hundreds of KB, too much
  for one prompt; narrow with `-pkg`, then add `-calls` for the slice.
- Brief-sized slice: `symtree -pkg internal/client <repo>`
- Call graph: `symtree -calls <repo> > out/proj.md`
- Who calls X: `grep -n 'X\.Method' out/proj.md` (or the func name) — callers
  list the edge inside their own `calls:` line.
- What does X call: read X's symbol line's `calls:` entry.
- One symbol: `grep -n '<Symbol>' out/proj.md`

## Output Format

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
- Reverse lookup is a grep over `calls:` lines — no separate index section.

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

## Verification

- `symtree -calls` on a known module shows the expected edges (e.g. a cmd
  package calling an internal package's exported funcs).
- The same run without `-calls` contains zero `calls:` lines.
- Spot-check one symbol: its signature matches `go doc` output for that
  package.
