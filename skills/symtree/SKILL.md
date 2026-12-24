---
name: symtree
description: "Map a codebase: symbols, signatures, stubs, call edges."
version: 0.5.2
author: Alexey Matvievsky / matvievsky, Hermes Agent
license: MIT
platforms: [linux, macos]
metadata:
  hermes:
    tags: [AST, codebase, symbols, call-graph, delegation, go, proto, protobuf]
---

# Symtree Skill

symtree builds a per-package tree of a codebase — types, funcs and methods
with exact signatures — methods include their receiver — exported flags, build
tags, `file:line` locations, stub markers, and optionally statically resolvable
call edges — through read-only source inspection. It never builds, runs, or
modifies the analyzed code, and the tool itself has zero module dependencies.

**Hard rule — before any code-level reading:** never answer a question about what
code DOES or CONTAINS — implementation depth, whether X is a stub, a
signature, the call graph, "is this wired up / really implemented" — with
`grep`, `find`, `ls -R`, or bulk source-file reads. That holds in ANY repo, including
one you believe you already know. Run `symtree` first; it is the exact, cheap
first step. "I know this repo" from memory or summaries is precisely the stale
state the tree exists to correct: after context compaction your code knowledge is
secondhand, and contracts/docs describe *intended*, not *actual*, behavior.
Package existence is never evidence of implementation depth. Models reach for
grep out of habit; resist it.

**Rule domain.** The rule above applies to code in a language symtree has an
extractor for. symtree builds its tree and resolves symbols over supported
source only; for any other language it produces no code analysis, so never
promise a symtree answer for a code-reality question outside the supported
languages. The Languages section names them.

**Scope guard — anti-over-trigger:** the rule targets symbol and
code-structure questions. It does not fire for configuration, infrastructure, or
non-code files, and it does not require re-running symtree when the exact file or
slice is already readable in the current, uncompacted context window — use what
is already in front of you. The trigger is a code-reality question you cannot
answer from what is already in context.

## When to Use

- Any question about implementation reality — "does X really work / is it a
  stub / what calls it / what is the signature / is this wired up" — even in a
  repo you think you know. Docs answer *intended*; the tree answers *actual*.
  Grep answering a code-level question is the failure mode, not the shortcut.
- Before writing a delegation brief: pull exact signatures so the delegate
  WIRES existing helpers instead of re-implementing them.
- Before delegating a blind-write slice: check the target symbols with
  `symtree -deps <pkg> .` and `symtree -def <Symbol> .`. A `-def` exit 1
  is the clean-slate check that the work is truly unwritten. Any hit
  gives an exact signature and a `file:line` anchor for the brief.
  Grep only on symtree output itself, never on source files, for this
  check.
- Duplication audits: "is X already implemented?" — query the tree, don't read
  whole files.
- Call graph questions: "what does X call", "who calls X" — run with `-calls`.
- After context compaction: recover "what is written vs missing" from a cached
  tree instead of re-reading the repo.
- Don't use for: LOC/language statistics — use a codebase-inspection tool;
  languages without an extractor — see the Languages section; or dynamic
  behavior such as reflection, plugins, and generated code paths.

## Delegation protocol

The hard rule above binds delegation as well as direct answers. A brief
built from grep anchors and a delegate that never sees the rule is the
observed failure mode. The three gates below close it.

**Gate 1 — coordinator, before dispatch.** Run this before writing the
brief, not after.

- Run `symtree -version`. A missing binary, or a version older than the
  repo skill version, blocks dispatch until Install is done. Fix the
  install first; do not dispatch on a stale binary.
- Run `symtree -deps <pkg> .` for every target package.
- Run `symtree -def <Symbol> .` for every signature the brief will
  name. Every anchor in the brief must come from this output.
- Add `-impl`, `-refs`, or `-callers` when the slice touches an
  interface, a shared helper, or a change with callers.
- Grep during brief assembly is allowed only on symtree output and on
  literal strings symtree does not index, such as error text or config
  keys. Grep for signatures, stubs, or callers is a gate failure.
- Paste the slice output into the brief. The brief is the only context
  the delegate receives.

**Gate 2 — delegate, STEP 0.** Skills do not reach a delegate on their
own, so the brief inlines this protocol. STEP 0 runs the exact
symtree commands from Gate 1 in one batched call, before any source
read or edit. A symbol missing from the tree, or a brief anchor that
differs from the tree, goes to the report as a blocker. It is never
resolved by silent grep recon.

**Gate 3 — delegate report and acceptance.** The report must contain a
`## Symtree evidence` section with one line each: binary version,
commands run verbatim, slices consumed, missing symbols. A report
without this section is incomplete. Before acceptance, the coordinator
checks the live transcript with `grep -c -i symtree <transcript-log>`.
A count of zero, or a missing evidence section, rejects the slice
even when build and test gates are green. Green gates prove the code
works. They do not prove the protocol was followed.

**Fallback.** When the binary cannot be installed, or the language
has no extractor, the brief states the fallback in plain text:
grep anchors plus `go doc` for Go. The coordinator records the
exception in the dispatch note. A silent skip is never acceptable.

## Prerequisites

- A symtree binary — see Install.
- A language server on PATH — only for `-impl`, `-refs`, `-warmup`, and
  optional. Without one those modes degrade to an AST fallback. Every other
  mode is AST-only and spawns no subprocesses.

## Install

1. Binary — for the published module prefer `go install` over a manual build;
   it stamps the module version and lands the binary on PATH at
   `$(go env GOPATH)/bin`:
   `go install github.com/matvievsky/symtree/cmd/symtree@latest`
   - Verify what landed, read-only: `go version -m "$(command -v symtree)"`
     — the `mod` line should show the version you expect. Tagged releases
     such as `@v0.2.0` are immutable on the module proxy; if `@latest`
     resolves to a stale build, install the tagged version instead.
   - If more than one `symtree` resolves on PATH — an older manual copy in,
     e.g., `~/.local/bin`, can shadow `$(go env GOPATH)/bin` — report the
     conflict to the user instead of removing files on your own.
   - Fall back to `go build -o symtree ./cmd/symtree` — workdir=repo
     checkout — only when the module is not fetchable or you need an unpushed local build.
2. Skill — install through the skills CLI — `npx skills add matvievsky/symtree`
   or `hermes skills install matvievsky/symtree/symtree`; it places the
   skill in the agent's skills directory for you.

## How to Run

**Session start:** run `symtree -warmup .` once to warm the shared
language-server daemon, so the first `-impl`/`-refs` query hits a warm index instead of
paying cold-start cost.

```
symtree [flags] <repo-dir> > out/<project>.md
```

Flags:

- `-deps [list]` — package view. Bare `-deps` or `-deps all` emits the
  package/module summary with symbol, type, and stub counts plus dependency
  counts, no signatures. A comma-separated list of path substrings instead
  filters the tree to matching packages; it keeps output brief-sized.
- `-def <name[,name...]>` — print the verbatim source of named declarations —
  funcs, methods, types — with doc comments. Name forms: `Tree`,
  `callRecorder.edge`, `(*callRecorder).edge`, `internal/symtree.Tree`.
  Missing symbol → stderr + exit 1. `-out json` supported.
- `-impl <symbol>` — list implementations of an interface. Language-server-backed with
  a best-effort AST fallback when no language server is available.
- `-refs <symbol>` — list every reference to a symbol — language-server-backed with the
  same fallback — including interface-dispatch call sites.
- `-callers` — emit a reverse call index, callee → sorted unique callers;
  implies `-calls`; the "what breaks if I change this" view. Markdown only.
- `-calls` — resolve statically derivable outgoing call edges per
  func/method. Default off; without it the output is byte-identical to the
  historical format.
- `-out <format>` — output format, default `md`: `md`, `json`, `yaml`,
  `mermaid`. Supported formats depend on the view: the tree accepts all
  four, navigation and definition views accept `md` and `json`, the callers
  view and the package summary accept `md` only. An unsupported combination
  exits 1. Mermaid renders the resolved call graph as a flowchart; it implies
  `-calls` and is deterministic — sorted, deduped nodes and edges.
- `-lang <name>` — target language, default `auto`, which detects the
  language from the target directory; an explicit value skips detection. The
  single language gate for both paths: extraction modes check the extractor
  registry, LSP modes check the language-server registry; see Languages.
- `-ignore <pat[,pat...]>` — comma-separated ignore patterns, merged with
  .symtreeignore rules. The value `none` disables all ignore rules. A
  per-root `.symtreeignore` file feeds the same matcher; its syntax is a
  gitignore-syntax subset: name patterns, `!` re-includes, trailing `/` for
  dir-only rules, `#` comments.
- `-tests` — include test files, excluded by default.
- `-warmup` — warm the LSP workspace index for the target language and exit.
- `-lsp-direct` — run the language server directly without the shared daemon,
  for strict sandboxes; combine with `-impl`/`-refs`/`-warmup`.
- `-version` — print `symtree <version>` and exit.

View selection: when several views are set, `-def` wins, then `-callers`,
then the package summary, then the `-out` format. LSP navigation modes —
`-impl`, `-refs`, `-warmup` — are mutually exclusive with each other and
with the AST views; `-out json` is an output modifier for them and
`-deps`/`-tests` are shared filters. `-lsp-direct` combines with exactly one
navigation mode.

## Languages

`-lang <name>` selects the language of the analyzed code; default `auto`
detects the language from the target directory — a `go.mod` marks Go, else any
`.proto` file marks Proto, else `.go` sources mark Go — and an explicit value
skips detection. It is the single language gate for both analysis paths:
extraction modes check the extractor registry, LSP navigation modes check the
language-server registry. An unknown language exits 1 and lists the available
names.

- **go — full support.** Extraction for every extraction mode, LSP navigation
  through its language server, and the AST fallback below.
- **proto — extraction and `-def` only.** Hand-written parser; no LSP
  navigation, no `-calls` resolution, `-tests` is a no-op, and
  `-impl`/`-refs`/`-warmup` are unsupported.
- **Fallback:** when no language server is on PATH, `-impl`/`-refs`/`-warmup`
  degrade to a best-effort AST scan and print a `⚠ fallback` note on
  stderr and exit 0.
- **Registry without extractors:** language-server specs also exist for
  `java`, `js`, `kotlin`, `python`, and `ts`, but no extractors for them, so
  only Go has LSP navigation today.
- **Extensibility:** the design is language-agnostic by construction — two
  unified interfaces keep adding a language small: implement
  `extractor.Extractor` and `Register` it for AST extraction, or add an
  `lspclient.ServerSpec` entry for navigation.

## Task → Command

Ready recipes per intent — reach for these instead of re-deriving flags:

- Understand project structure → `symtree .`; then `grep '^## ' out/proj.md`
  for the package inventory
- Package map of a big repo → `symtree -deps .`
- Brief-sized slice for a delegate → `symtree -deps internal/client .`
- What does X call / trace a flow → `symtree -calls -deps <target> .`
- Reverse: what breaks if I change X → `symtree -callers .` then grep the
  callee; or `grep -n 'X\.Method' out/proj.md` on a cached tree
- Call graph as a diagram → `symtree -out mermaid -deps <target> .`
- Read one declaration exactly → `symtree -def Symbol .` — INSTEAD OF
  `cat`/`sed` on the file; returns only the declaration with doc comments
- What implements interface X → `symtree -impl X .` — INSTEAD OF grepping
  for the type name; the language server resolves embedding and interface dispatch
- Where is X used → `symtree -refs X .` — INSTEAD OF grep; includes
  interface-typed call sites grep cannot see
- Warm the daemon before a navigation burst → `symtree -warmup .`
- Find unfinished work → `symtree . | grep STUB`
- One symbol's signature → `symtree -deps <p> . | grep '<Symbol>'`

## Output Format

- The markdown header carries the root path, a generated timestamp, and a rough
  token-budget estimate — `~N tokens` or `~N.Nk tokens`, body bytes / 4 —
  check it before feeding a slice to a subagent.
- `## <pkg> (N)` section per package, N = the package's symbol count; no
  `### types` / `### funcs/methods` subheadings. A blank line separates the
  type block from the func block inside a section.
- Symbol line: `SIGNATURE @ file:line · exported` — no backticks; `file:line`
  is package-relative — relative to the package dir. Method signatures include
  the receiver, e.g. `Flush() error` on `Store`. Struct/interface members nest
  two spaces under the symbol: `  - name type`.
- Call edges appear under the symbol as a two-space-indented line
  `  - calls: edge, edge` when `-calls` is on and edges exist.
- Edge shapes: same-package package-level funcs render bare, e.g. `NewRunner`;
  `Type.Method` for same-package method calls with an inferable receiver,
  e.g. `Job.trim`; `pkg.Func` for cross-package calls, e.g. `alpha.Normalize`.
  Sorted and deduplicated per symbol.
- Stub markers append `· **STUB:MARKER**` to the symbol line: `STUB:panic`,
  `STUB:nobod`, `STUB:unsupported-file`, `STUB:not-implemented`,
  `STUB:todo`, `STUB:todo-comment`.
- Footer: `_total: N symbols across M packages_`.

## Call Graph — v1 limits

- Resolved: same-package func calls; cross-package calls mapped through the
  module manifest; method calls whose receiver type is inferable — the method's
  own receiver, a `var` declaration, a composite-literal assignment, or a
  parameter of concrete type.
- Skipped — no edge, by design: builtins, closures, interface-typed
  receivers, external packages, chained selectors, struct-field selectors.
  Absence of an edge does NOT mean the call does not exist.
- Interface dispatch is invisible: the AST-only extractor cannot tell which
  concrete type backs an interface value. Before trusting a missing edge in a
  refactor, recover implementations with `symtree -impl <Interface> .` —
  language-server-backed with an AST fallback — instead of grep.
- `-deps` and `-calls` combine: resolution covers every package of the module;
  the filter only narrows the rendered output.
- Reverse lookup: `-callers` emits a dedicated callee → callers index; on a
  cached tree, grep the `calls:` lines instead.

## Pitfalls

1. Package paths in the tree are relative directories, e.g. `internal/client`,
   not import paths. Fine for wiring; note it when import paths matter.
2. Test files are excluded by default — add `-tests` when test
   helpers matter.
3. Stub detection is heuristic. Error-literal markers match by PREFIX,
   case-insensitive and trimmed: a string containing "todo" mid-text is NOT a
   stub, but a function whose error starts with a marker is. Verify before
   concluding.
4. The tree is derived state: regenerate after every committed slice and never
   hand-edit it.
5. Keep output small — a full module runs to thousands of symbols. Generate
   per-package slices, or query a cached tree with grep/sed section reads
   instead of reading the whole file.
6. Stop signal: if the output exceeds ~300 lines, do NOT read it whole — rerun
   with `-deps` for the subtree you need. A wall of lines burns context and hides
   the answer.
7. Noisy generated code bloats the map — during the `-deps` summary recon phase, move
   it into `.symtreeignore` to keep the package summary focused.
8. Dispatching a brief assembled from grep recon feels faster and breaks
   the Delegation protocol. The cost lands in the delegate: invented
   anchors, a false API name, and zero symtree calls in the transcript.
   Gate 1 runs before the brief exists. Gate 3 checks the transcript
   before acceptance.

## Verification

- `symtree -calls` on a known module shows the expected edges, e.g. a cmd
  package calling an internal package's exported funcs.
- The same run without `-calls` contains zero `calls:` lines.
- Spot-check one symbol: its signature matches the declaration in the source file.
