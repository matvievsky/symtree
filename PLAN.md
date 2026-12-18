# Improvement plan

Owner decisions (18.12.2026, chat):

1. **Call graph is required.** Every func/method symbol records its statically
   resolvable outgoing calls, behind a `-calls` flag (default off — output stays
   byte-identical without it). Reverse lookup ("who calls X") is a grep over
   the calls lines; no separate index section.
2. **Method signatures include the receiver** (`func (p Point) Norm() float64`).
   Byte-compatibility with the original single-file tool is dropped here.
3. **Stub detection tightens**: error-literal markers match by prefix, not
   substring, killing false positives like "processing todo item".
4. **LLM eval expands** beyond 4 questions and covers the call graph.
5. **The repo ships a Hermes skill** (`skills/symtree/SKILL.md`) so any agent
   can install and use symtree — the point of the tool is faster agent
   development.

## Queue (strictly sequential; coordinator verifies each item before the next)

| # | Item | Acceptance | Status |
|---|------|------------|--------|
| Q1 | Call graph (`-calls`) | `make fmt vet test` green; default output byte-identical (existing goldens untouched); new resolution tests pass; `symtree -calls` shows real edges on the bench fixture | pending |
| Q2 | Receiver in signatures + stub prefix tightening | signature test updated to receiver form; false-positive regression test passes; goldens change only where a method receiver appears | pending |
| Q3 | Eval expansion | at least 8 questions including call-graph ones; `make eval` runs against the local endpoint; honest numbers reported as-is | pending |
| Q4 | Hermes skill + README install docs | skill installs into `~/.hermes/skills/`, documents all flags incl. `-calls`; README install section added | pending (coordinator) |

## Contract (Q1 — pinned for dependent items)

- `Symbol.Calls`: string slice, json tag `calls,omitempty`. Entries:
  - `pkgpath.Func` — in-tree package-level call (same-package included),
  - `Type.Method` — same-package method call with an inferable receiver
    (own receiver, `var` declaration, composite literal, or parameter type).
  - Sorted, deduplicated. Skipped in v1: builtins, closures, interface-typed
    receivers, external packages, chained/field selectors.
- `Options.WithCalls` bool; CLI flag `-calls` (default false).
- Markdown: indented line `    - calls: a, b.Method` under the symbol line.
- With the flag off, `Calls` stays empty: JSON omits it, markdown unchanged,
  existing goldens byte-identical (protected).

## Log

- 18.12.2026: plan recorded; Q1 dispatched.
- 18.12.2026: owner decision — after the full implementation (Q1-Q4) is
  verified and before the final push, clean PLAN.md out of the repo
  (git rm in the final docs commit).
