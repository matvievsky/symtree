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
| Q1 | Call graph (`-calls`) | `make fmt vet test` green; default output byte-identical (existing goldens untouched); new resolution tests pass; `symtree -calls` shows real edges | done 19.12 (5e5ea7b core, 9d1ed50 tests; verified: acceptance green, golden diff 0 bytes, cross-filter edges resolve, JSON calls key present) |
| Q2 | Receiver in signatures + stub prefix tightening | signature test updated to receiver form; false-positive regression test passes; goldens change only where a method receiver appears | done 19.12 (29a72b0 receiver rendering, fb36115 prefix stub markers; verified: acceptance green, goldens 0 bytes, manifest stores no signatures, compression 1.603x -> 1.560x reported as-is) |
| Q3 | Eval expansion + call-graph coverage | at least 8 questions including call-graph ones; `make eval` runs against the local endpoint; honest numbers reported as-is; corpus decision for call edges (see carry-over) | done 19.12 (79f3b64 harness+corpus, 7e1fd8e EVAL.md; verified: independent make eval re-run reproduced 9/10 raw vs 10/10 symtree, 1.2x token reduction; frozen files 0 bytes) |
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
- Accepted deviation (verified 19.12): when WithCalls is set, Extract clears
  PkgFilter for the scan (resolution covers every module package) and applies
  the filter only at tree assembly; `-pkg` + `-calls` together resolve edges
  across the filter boundary.

## Log

- 18.12.2026: plan recorded; Q1 dispatched.
- 18.12.2026: owner decision — after the full implementation (Q1-Q4) is
  verified and before the final push, clean PLAN.md out of the repo
  (git rm in the final docs commit).
- 19.12.2026: Q1 verified and closed (5e5ea7b core, 9d1ed50 tests).
  Carry-over to Q3: the bench fixture contains NO resolvable call edges
  (only builtins and field-selector calls, verified on disk) — Q3 must either
  extend genfixture with call-edge scenarios or pick a different eval corpus,
  and report the choice.
- 19.12.2026: Q2 verified and closed (29a72b0 receiver rendering, fb36115
  prefix stub markers). Manifest stores no signatures; compression ratio
  shifted 1.603x -> 1.560x (longer signatures), reported as-is.
- 19.12.2026: Q3 verified and closed (79f3b64 harness+corpus, 7e1fd8e
  EVAL.md). Independent re-run of make eval reproduced the recorded numbers
  exactly (temp 0, deterministic): raw 9/10 vs symtree 10/10, 1.2x fewer
  prompt tokens. EVAL.md created fresh (it did not exist before; the brief
  anchor was wrong — code/doc on disk wins). Options field is IncludeTests,
  not WithTests (code won).
