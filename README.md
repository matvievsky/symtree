# symtree

A read-only `go/ast` symbol/interface tree extractor for Go codebases.

`symtree` lists every type, struct, interface, function, and method in a Go
tree with its full signature, `file:line`, exported flag, build tags, and
stub markers (`panic` / `nobod` / `unsupported-file` / `not-implemented` /
`todo` / `todo-comment`), grouped by package. The result is a compact,
precise code summary meant to feed LLM agent briefs and delegation context
instead of reading whole files.

**Design constraints:** single-purpose, deterministic, standard library only
— zero dependencies (no cobra, no viper). The CLI is `symtree [flags] <dir>`
built on the `flag` package. Output format is stable and backward-compatible.

## Why

When an LLM agent (or a human) needs to understand an unfamiliar Go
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

## Usage

```
symtree [flags] <dir>

Flags:
  -json         emit machine-readable JSON instead of markdown
  -with-tests   include _test.go files (excluded by default)
  -pkg a,b      comma-separated package-path substrings to include
                (e.g. -pkg internal/client,internal/apply)
```

Examples:

```sh
symtree .                          # markdown tree of the current module
symtree -json ./... > tree.json    # machine-readable form
symtree -pkg internal/store .     # only packages whose path contains "internal/store"
symtree -with-tests .              # include test files
```

Skipped automatically: `.git`, `vendor`, `testdata`, `node_modules`, and
any dot- or underscore-prefixed directory. Parse failures are reported as
warnings on stderr; extraction never fails on a broken file.

### Example output

```markdown
# symtree — ./bench/testdata/fixture

_generated … · read-only go/ast inspection · _test.go excluded unless -with-tests_

## store  (8 symbols)

### types (2)

- `interface Store` — store/store.go:11 · exported
    - Get(ctx context.Context, key string) ([]byte, error)
    - Put(ctx context.Context, key string, value []byte) error
    ...

### funcs/methods (6)

- `func NewMemStore(ttl int) *MemStore` — store/store.go:25 · exported

...

- `func ScanItems(prefix string)` — cache/stubs.go:3 · exported · **STUB:panic**
- `func ScanKeys(labels map[string]int) int` — cache/stubs.go:8 · exported · **STUB:todo-comment**
- `func LegacySync(dir string) error` — compat/compat_asm.go:6 · exported · **STUB:nobod**
```

JSON output mirrors the same structure (`generated`, `packages[]` with
`path` and `symbols[]` entries carrying `kind`, `name`, `exported`,
`signature`, `file`, `line`, `members`).

## Benchmarks

All benchmark numbers below were measured on an Apple M4 Max with the Go
toolchain on this machine. Reproduce with `make bench` (full suite) or
`make bench-fast` (quick subset). The fixture is a deterministic generated
codebase checked in under `bench/testdata/fixture` (regenerate with
`make fixture`; output is byte-identical every run).

### Fixture codebase (checked in, deterministic)

Fixture: 57 Go files, 2,170 lines, 47,657 bytes, 275 symbols across 19
packages, including stubs, build tags, assembly-backed declarations, and
decoy directories (`vendor/`, `node_modules/`, `.hidden/`, `_private/`,
`testdata/`) that must be skipped.

| Benchmark | Result |
|---|---|
| Extraction throughput | 986,522 lines/sec · 25,378 files/sec · 21.7 MB/s |
| Memory per extraction | 1,534,072 B/op · 28,472 allocs/op |
| Output compression | 1.6x smaller than raw source (47,657 → 29,381 bytes) |
| Symbol coverage | 100.00% (275/275 manifest symbols found) |

The fixture is deliberately declaration-dense (little comment or body
volume), so 1.6x is a floor, not a typical result — see below.

### Real-world example: canarynet (cnet/ tree)

Measured read-only against a real ~89k-line Go codebase:

| Metric | Value |
|---|---|
| Raw Go source (non-test, symtree skip rules applied) | 2,951,501 bytes (392 files) |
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
SYMTREE_BENCH_DIR=/path/to/large/go/tree make bench
```

## LLM context evaluation (optional)

`cmd/symtree-eval` is a separate binary (not a symtree subcommand) that
measures how much smaller and more precise the context is when an LLM
answers fixed code questions using symtree output vs. raw files. It reads
its connection settings from a `.env` file:

```sh
cp .env.example .env   # then edit LLM_BASE_URL, LLM_API_KEY, LLM_MODEL
make eval              # runs the harness against the fixture
```

`.env` is gitignored; only `.env.example` (placeholders) is committed. An
OpenAI-compatible endpoint works; the example points at a local server.

Measured result on the fixture (local endpoint, 4 fixed questions, 8 calls):
4/4 correct with both contexts; **1.6x fewer prompt tokens** with symtree
context (52,488 → 32,536).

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
cmd/symtree-eval/  optional LLM evaluation harness (separate binary)
internal/symtree/  extraction + rendering library, with unit tests
bench/             benchmarks, fixture generator, checked-in fixture
.githooks/         pre-commit / pre-push hooks (run make targets)
```

## License

MIT — see [LICENSE](LICENSE).
