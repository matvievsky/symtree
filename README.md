# symtree

[![CI](https://github.com/matvievsky/symtree/actions/workflows/ci.yml/badge.svg)](https://github.com/matvievsky/symtree/actions/workflows/ci.yml)
[![SkillShield](https://github.com/matvievsky/symtree/actions/workflows/skill-scan.yml/badge.svg)](https://github.com/matvievsky/symtree/actions/workflows/skill-scan.yml)
![Coverage](.github/badges/coverage.svg)
[![Release](https://img.shields.io/github/v/release/matvievsky/symtree)](https://github.com/matvievsky/symtree/releases)
![Go Version](https://img.shields.io/github/go-mod/go-version/matvievsky/symtree)
[![Dependencies](https://img.shields.io/badge/deps-0-brightgreen)](https://github.com/matvievsky/symtree/blob/main/go.mod)
[![License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

A read-only symbol/interface tree extractor for codebases — language-agnostic
by design.

`symtree` lists every type, struct, interface, function, and method in a
tree with its full signature (methods include their receiver), `file:line`,
exported flag, build tags, stub markers (`panic` / `nobod` /
`unsupported-file` / `not-implemented` / `todo` / `todo-comment`), and
optionally statically resolved outgoing call edges — grouped by package. The
result is a compact, precise code summary meant to feed LLM agent briefs and
delegation context instead of reading whole files.

**Design constraints:** single-purpose, deterministic, standard library only
— zero dependencies. Language-agnostic at the interface level: extraction
sits behind the `extractor` contract, navigation behind the `lspclient`
language-server registry. The CLI is `symtree [flags] <dir>`
built on the `flag` package. Output format is stable; call edges are
additive — they appear only with `-calls`.

## Why

When an LLM agent (or a human) needs to understand an unfamiliar
codebase, reading whole files burns context on imports, comments, blank
lines, and function bodies that rarely matter for orientation. `symtree`
gives you the skeleton: what exists, where it lives, what it looks like,
and which parts are stubs — in a fraction of the bytes.

## Install

```sh
go install github.com/matvievsky/symtree/cmd/symtree@latest
```

Or build from source:

```sh
git clone https://github.com/matvievsky/symtree
cd symtree
make build   # produces bin/symtree and bin/symtree-eval
```

### Prebuilt binaries

Every [release](https://github.com/matvievsky/symtree/releases) ships static,
CGO-free binaries for Linux, macOS, and Windows — no Go toolchain required.
Handy for isolated containers and machines without Go:

```sh
# Linux (amd64)
curl -fsSL -o symtree \
  https://github.com/matvievsky/symtree/releases/latest/download/symtree-linux-amd64
chmod +x symtree

# macOS (Apple Silicon)
curl -fsSL -o symtree \
  https://github.com/matvievsky/symtree/releases/latest/download/symtree-darwin-arm64
chmod +x symtree

# verify against the published checksums
curl -fsSL -O https://github.com/matvievsky/symtree/releases/latest/download/SHA256SUMS.txt
sha256sum -c SHA256SUMS.txt 2>/dev/null || shasum -a 256 -c SHA256SUMS.txt
```

Available targets: `linux/amd64`, `linux/arm64`, `darwin/amd64`,
`darwin/arm64`, `windows/amd64` (`.exe`). The basic AST modes (`tree`,
`-def`, `-calls`, `-out mermaid`, …) need nothing else installed — no
language server required; the LSP modes (`-impl`, `-refs`, `-warmup`) use a
language server when one is on PATH, and `-impl`/`-refs` fall back to a
best-effort AST scan when one is not.

## Language support

The design is language-agnostic: AST extraction sits behind the `extractor`
contract, and LSP navigation behind the language-server registry. Two
extractors are implemented today: `go` and `proto`. Go has full support —
extraction plus LSP navigation through its language server (gopls), with an
AST fallback when the server is missing. Proto supports extraction and `-def`
only, via a hand-written parser: no language-server navigation, no `-calls`
resolution, `-tests` is a no-op, and `-impl`/`-refs`/`-warmup` are
unsupported. The language-server registry also carries specs for `java`, `js`,
`kotlin`, `python`, and `ts`, but no extractors for them — navigation is
implemented for Go only. Adding a language means implementing the extractor
interface and registering it, and/or adding a language-server spec. See the
skill's Languages section for the full contract.

## Usage

```text
Usage of symtree [flags] <dir>:

Views & Navigation:
  -deps [list]
        without args (or "all"): emit package/module summary & dependency counts;
        with comma-separated paths (e.g. -deps internal/store,api): filter tree to matching modules
  -def string
        extract verbatim source of named declarations (comma-separated)
  -impl string
        list implementations of a symbol (LSP with AST fallback)
  -refs string
        list all references to a symbol (LSP with AST fallback)
  -callers
        emit reverse call index: callee -> callers

Modifiers & Filters:
  -calls
        include outgoing call edges per symbol
  -out string
        output format: md, json, yaml, mermaid (default "md")
  -lang string
        target language(s): auto, go, proto (default "auto")
  -ignore string
        comma-separated ignore patterns merged with .symtreeignore ("none" disables all)
  -tests
        include test files (*_test.go, etc.)

System:
  -warmup
        pre-warm the LSP workspace index for target language and exit
  -lsp-direct
        run LSP server directly without shared background daemon
  -version
        print version and exit
```

Language selection is automatic — the `-lang` default `auto` detects the
language from the target directory, across `go` and `proto`. The design is
language-agnostic by construction — extraction checks the `extractor`
registry, LSP navigation the language-server registry; see Language support
above for what is implemented today. `-out` defaults to `md`.

### Output formats

Which `-out` formats apply depends on the view:

| View | Formats |
|---|---|
| tree | `md` (default), `json`, `yaml`, `mermaid` |
| `-def`, `-impl`, `-refs` | `md`, `json` |
| `-callers`, `-deps` package summary | `md` |

The LSP modes (`-impl`, `-refs`, `-warmup`) query a local language server
over JSON-RPC 2.0 (stdio); `-impl` and `-refs` fall back to a best-effort
AST scan when no language server is available. Every other mode is AST-only
and never spawns a subprocess.

Examples:

```sh
symtree .                          # markdown tree of the current module
symtree -out json . > tree.json    # machine-readable form
symtree -out yaml . > tree.yaml    # YAML form
symtree -deps .                    # package/module summary with dependency counts
symtree -deps internal/store .     # filter the tree to modules whose path matches
symtree -tests .                   # include test files
symtree -calls .                   # include resolved call edges
symtree -out mermaid .             # flowchart view
symtree -callers .                 # reverse index: who calls what
```

Skipped automatically: `.git`, `vendor`, `testdata`, `node_modules`, and
any dot- or underscore-prefixed directory. Parse failures are reported as
warnings on stderr; extraction never fails on a broken file.

Scan scope is adjustable with ignore rules: a per-root `.symtreeignore`
file (one pattern per line) and comma-separated `-ignore` patterns feed
one matcher, and the last matching rule wins — so a `!` re-include must
come after the rule it re-includes. The supported gitignore-syntax
subset: patterns without `/` match a file or directory name at any depth
(`*.min.js`, `mocks`); patterns with `/` (or a trailing `/`) match the
slash-separated path relative to the scan root (`gen/`,
`internal/mocks/**`); a trailing `/` restricts a rule to directories;
`**` spans zero or more path segments; `*` and `?` match within one
segment and `[a-z]` classes are supported; `#` comments and blank lines
are dropped. `-ignore none` disables both sources for a full scan. When
rules cut files or directories, a hint line follows the header metadata:
`_skipped N files via .symtreeignore (pass -ignore none to inspect)_`
(`N files and M dirs` when both counters are non-zero). `-def` still
resolves ignored declarations and marks them with a trailing
` [ignored]`. During the `-deps` package-summary phase, move noisy
generated code into `.symtreeignore` to keep the map focused.

### Example output

```markdown
# symtree — ./bench/testdata/fixture

_generated … · ~6.4k tokens · read-only AST inspection_

## store (8)
- interface Store @ store.go:11 · exported
  - Get(ctx context.Context, key string) ([]byte, error)
  - Put(ctx context.Context, key string, value []byte) error
  ...

- func NewMemStore(ttl int) *MemStore @ store.go:27 · exported

...

- func ScanItems(prefix string) @ stubs.go:3 · exported · **STUB:panic**
- func ScanKeys(labels map[string]int) int @ stubs.go:8 · exported · **STUB:todo-comment**
- func LegacySync(dir string) error @ compat_asm.go:6 · exported · **STUB:nobod**

---
_total: 273 symbols across 23 packages_
```

The header's `~N tokens` is a rough budget estimate (output bytes / 4) — check
it before feeding a slice to an LLM so you know whether it fits a subagent's
context or needs narrowing with `-deps`.

The `-out json` rendering mirrors the same structure (`generated`,
`packages[]` with `path` and `symbols[]` entries carrying `kind`, `name`,
`exported`, `signature`, `file`, `line`, `members`, and `calls` when `-calls`
is on); `-out yaml` carries the same data.

Method signatures include the receiver. With `-calls`, func/method lines may
carry an indented call-edges line (two-space indent, sorted and
deduplicated per symbol):

```markdown
- func (r *Runner) Run(items []string) int @ alpha.go:34 · exported
  - calls: Runner.Label, helperFormat
- func (j *Job) Run() string @ beta.go:21 · exported
  - calls: alpha.Normalize, Job.trim
```

Same-package package-level funcs render bare (`helperFormat`), same-package
method calls with an inferable receiver keep `Type.Method` (`Job.trim`),
and cross-package funcs keep the full `pkg.Func` (`alpha.Normalize`),
mapped through the root module manifest. Builtins, closures, interface-typed
receivers, external packages, and chained/field selectors are skipped by
design — absence of an edge does not mean the call does not exist.
`-deps` and `-calls` combine: resolution covers the whole module, the filter
only narrows the rendered output.

## Exact declaration source: `-def`

`-def` prints the verbatim source of named declarations — functions, methods
(value or pointer receiver), structs, interfaces, type aliases — including
their doc comments, sliced byte-for-byte from the original file. Use it
instead of `cat`/`sed` when you need one declaration, not a whole file.

Name forms: `Tree` (bare name), `callRecorder.edge` or
`(*callRecorder).edge` (method; the receiver is normalized),
`internal/symtree.Tree` (package-qualified). Comma-separated lists extract
several symbols at once; `-deps` and `-tests` filter as usual. A missing
symbol is reported on stderr and exits 1.

```sh
symtree -def Tree .
symtree -def Extract,callRecorder.edge .
symtree -def internal/symtree.Tree -out json .
```

Real output (this repo):

````markdown
## internal/symtree.Tree — internal/symtree/symtree.go:62-72

```go
// Tree is the extraction result for one codebase.
type Tree struct {
	// Root is the absolute path of the scanned directory.
	Root string
	// Generated is the scan timestamp (UTC).
	Generated time.Time
	// Packages lists packages with at least one symbol, sorted by path.
	Packages []Package
	// Warnings collects per-file read and parse failures.
	Warnings []Warning
}
```
````

With `-out json` the same data is emitted as a list of objects carrying
`pkg`, `kind`, `name`, `file`, `start_line`, `end_line`, and `source`.

## LSP navigation: `-impl`, `-refs`, `-warmup`

Interface dispatch is invisible to the AST extractor alone: the tree cannot
tell which concrete type backs an interface value. The LSP modes close that
gap by querying a local language server over JSON-RPC 2.0 (stdio) through
`internal/lspclient` — still zero module dependencies, standard library only.

**The language server is used by `-impl`, `-refs`, and `-warmup` only.**
Every other mode (`-def`, `-deps`, `-calls`, `-callers`, `-out`, plain tree)
runs on the AST extractor alone and never spawns a subprocess. When no
language server is available, `-impl` and `-refs` fall back to a best-effort
AST scan and report the fallback on stderr.

Install a language server once if you want the LSP-backed modes to run
against the real index (see Language support for the current implementation).

By default the modes talk to a shared background daemon, so the workspace
index stays warm between CLI calls. `-lsp-direct` runs the server directly
without the daemon — for strict sandboxes where background processes or Unix
sockets are not allowed.

### `-impl` — who implements this interface

```sh
symtree -impl Store bench/testdata/fixture
```

Real output:

```markdown
## implementations of Store (store/store.go:11)

- `type MemStore struct {` — store/store.go:20
```

### `-refs` — every use site of a symbol

```sh
symtree -refs Tree .
```

Real output (truncated):

```markdown
## references to Tree (internal/symtree/symtree.go:63)

- `internal/symtree/calls.go:200` — `func (r *callRecorder) resolve(tree *Tree) {`
- `internal/symtree/render.go:23` — `func (t *Tree) Markdown(w io.Writer) {`
- `internal/symtree/render.go:99` — `func (t *Tree) Mermaid(w io.Writer) {`
...
```

`-impl` and `-refs` accept the same name forms as `-def`, honor `-deps` and
`-tests` as resolution filters, and support `-out json`
(`target` + `locations[]` with `file`, `line`, `col`, `snippet`).

### `-warmup` — pre-warm the daemon at session start

```sh
symtree -warmup .
```

```
gopls warmed up for . in 200ms
```

Run it once at the beginning of an agent session (or before a burst of
`-impl`/`-refs` queries): the first LSP call then hits a warm index instead
of paying cold-start indexing cost.

## Project diagram

How a package flows through symtree, shown on the benchmark fixture's
`store` package (`interface Store` with one implementation, `MemStore`):

```mermaid
flowchart LR
    classDef input fill:#f0f9ff,stroke:#0284c7,stroke-width:1.5px,color:#0c4a6e
    classDef core fill:#e0f7fa,stroke:#00ADD8,stroke-width:2px,color:#004d61
    classDef ext fill:#fff7ed,stroke:#ea580c,stroke-width:1.5px,stroke-dasharray: 4 2,color:#7c2d12
    classDef output fill:#f8fafc,stroke:#475569,stroke-width:1.5px,color:#0f172a
    classDef agent fill:#cffafe,stroke:#007d9c,stroke-width:2px,color:#003644

    subgraph IN["1. Codebase & Filter"]
        SRC["Source files"]:::input
        IGN[".symtreeignore<br/>-ignore / -lang"]:::input
    end

    subgraph CORE["2. Symtree Core (in-process, zero-deps)"]
        EXT["Extractor Registry"]:::core
        LSP["LSP Bridge (stdio (if installed), JSON-RPC)<br/>+ AST fallback"]:::core
    end

    SRV(["External LSP Servers"]):::ext

    subgraph OUT["3. Agent Context"]
        MAP["Map & Graphs<br/>tree · -deps · -calls · -out mermaid"]:::output
        DEF["Exact Source<br/>-def (incl. ignored)"]:::output
        NAV["Semantic Nav<br/>-impl · -refs · -warmup"]:::output
    end

    AGT(["LLM Agent / Harness"]):::agent

    SRC --> EXT
    IGN -.-> EXT
    EXT --> MAP
    EXT --> DEF
    EXT -.->|"symbol coords"| LSP
    LSP <-.-> SRV
    LSP --> NAV

    MAP --> AGT
    DEF --> AGT
    NAV --> AGT
    AGT ==>|"write / edit · tune ignore & re-scan"| IN

    style IN fill:#f8fafc,stroke:#bae6fd,stroke-width:1px,color:#0369a1
    style CORE fill:#ecfeff,stroke:#00ADD8,stroke-width:2px,color:#00607a
    style OUT fill:#f8fafc,stroke:#cbd5e1,stroke-width:1px,color:#334155
```

The agent gets from each path: precise declaration source and a call graph
from the AST extractor; concrete implementations and reference sites
(including interface dispatch) from the language server.

## Version

`make build` stamps the binary with the current git description:

```sh
make build
./bin/symtree -version   # e.g. "symtree v0.1.0"
```

The stamp comes from `git describe --tags --always --dirty` injected via
`-ldflags -X` into `internal/version.Version` (see the `LDFLAGS` variable in
the Makefile). Unstamped builds — plain `go build`, `go install`, or a tree
outside git — report `dev`. Releases are tagged `vX.Y.Z`, so
`go install github.com/matvievsky/symtree/cmd/symtree@latest` now resolves
to a real version.

## Agent skills

The repo ships one installable agent skill:

- `skills/symtree/` — the tool reference: when to use symtree, all flags
  including `-calls` and `-lang`, output format, call-graph limits, language
  support, and verification steps. Single source of truth for the symtree
  interface.

Install it into your agent's skills directory:

```sh
# Hermes Agent — from the hub (the repo is indexed on skills.sh;
# `hermes skills update` picks up new releases)
hermes skills install matvievsky/symtree/symtree

# Claude Code
cp -R skills/symtree ~/.claude/skills/

# OpenAI Codex
cp -R skills/symtree ~/.codex/skills/
```

Or symlink it to stay in sync with the repo:

```sh
ln -s "$PWD/skills/symtree" ~/.hermes/skills/symtree
# same line for ~/.claude/skills/ and ~/.codex/skills/
```

## Benchmarks

All benchmark numbers below were measured on an Apple M4 Max on this
machine. Reproduce with `make bench` (full suite) or
`make bench-fast` (quick subset). The fixture is a deterministic generated
codebase checked in under `bench/testdata/fixture` (regenerate with
`make fixture`; output is byte-identical every run).

### Fixture codebase (checked in, deterministic)

Fixture: a reference corpus of 57 source files (Go), 2,170 lines,
47,657 bytes, 275 symbols across 19 packages, including stubs, build tags,
assembly-backed declarations, and decoy directories (`vendor/`,
`node_modules/`, `.hidden/`, `_private/`, `testdata/`) that must be
skipped.

| Benchmark | Result |
|---|---|
| Extraction throughput | 986,522 lines/sec · 25,378 files/sec · 21.7 MB/s |
| Memory per extraction | 1,534,072 B/op · 28,472 allocs/op |
| Output compression | 1.6x smaller than raw source (47,657 → 29,381 bytes) |
| Symbol coverage | 100.00% (275/275 manifest symbols found) |

The fixture is deliberately declaration-dense (little comment or body
volume), so 1.6x is a floor, not a typical result — see below.

### Real-world example

Measured read-only against a real ~89k-line codebase:

| Metric | Value |
|---|---|
| Raw source (non-test, symtree skip rules applied) | 2,951,501 bytes (392 files) |
| symtree markdown output | 527,794 bytes |
| Compression | **5.6x smaller** |
| Symbols reported | 4,350 across 49 packages |

Real code carries comments, bodies, and imports — exactly what symtree
compresses away — so the ratio is much higher than on the fixture.

### Coverage correctness

`TestSymbolCoverage` (part of `make bench` / `make bench-fast`) compares
extraction against `manifest.json` — the generator's inventory of every
symbol it declared — and fails if any symbol is missed. It also asserts the
decoy directories are never reported.

### Large codebases

Point the benchmarks at any tree instead of the fixture:

```sh
SYMTREE_BENCH_DIR=/path/to/large/source/tree make bench
```

## LLM context evaluation (optional)

`cmd/symtree-eval` is a separate binary (not a symtree subcommand) that
measures how much smaller and more precise the context is when an LLM
answers fixed code questions using symtree output vs. raw files. It runs
against a dedicated eval corpus at `eval/testdata/corpus` — the benchmark
fixture contains no resolvable call edges, so the corpus adds deliberate
call-graph scenarios (same-package, cross-package, method, and absence
cases). The full protocol, question list, and per-question results live in
[EVAL.md](EVAL.md).

```sh
cp .env.example .env   # then edit LLM_BASE_URL, LLM_API_KEY, LLM_MODEL
make eval              # runs the LLM eval against the eval corpus
```

`.env` is gitignored; only `.env.example` (placeholders) is committed. An
OpenAI-compatible endpoint works; the example points at a local server.

Measured result (local endpoint, 10 fixed questions covering the call
graph, one honest pass per context): raw context 10/10 correct, symtree
context 10/10; **1.4x fewer prompt tokens** with symtree context
(7,143 → 5,103). All verdicts are reported as-is from one honest pass
per context.

## Development

```sh
make build   # compile cmd/symtree and cmd/symtree-eval into bin/
make test    # unit tests (extraction logic + golden output)
make bench   # full benchmark suite (fixture is regenerated first)
make fmt vet # gofmt + go vet
```

### Git pre-hooks (benchmarks as pre-hooks, driven by make)

```sh
make hooks
```

sets `core.hooksPath` to `.githooks/`:

- **pre-commit** → `make bench-fast` — symbol-coverage test plus a quick
  100ms benchmark subset (throughput + compression).
- **pre-push** → `make bench` — the full benchmark suite.

A commit or push that regresses the benchmarks fails the hook.

## Layout

```
cmd/symtree/       CLI entry point (stdlib flag only)
cmd/symtree-eval/  optional LLM evaluation tool (separate binary)
internal/symtree/  extraction + rendering library, with unit tests
internal/lspclient/ language-server JSON-RPC client for -impl / -refs / -warmup
internal/version/  build-time version stamp (ldflags)
bench/             benchmarks, fixture generator, checked-in fixture
eval/testdata/     dedicated eval corpus (call-graph scenarios)
skills/symtree/    Hermes Agent skill (installable)
.githooks/         pre-commit / pre-push hooks (run make targets)
```

## License

MIT — see [LICENSE](LICENSE).
