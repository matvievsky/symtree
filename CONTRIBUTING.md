# Contributing

symtree is a read-only Go codebase mapper: `go/ast` in, markdown/JSON/mermaid out.
It never builds, runs, or modifies the code it analyzes.

## Requirements

- Go 1.27+ (go.mod declares `go 1.27`)
- `gopls` on PATH for the LSP modes (`-impl`, `-refs`, `-warmup`)
- GNU make

## Setup

```bash
git clone <repo> && cd symtree
make hooks        # wire up pre-commit/pre-push benchmarks
go build ./...
```

## The gates

All must pass before a commit is worth pushing:

| Command | Purpose |
| --- | --- |
| `make fmt` | gofmt all sources |
| `make vet` | go vet |
| `make test` | unit tests |
| `make bench-fast` | quick benchmark subset (also the pre-commit hook) |
| `make skill-check` | Vale prose lint + SkillShield scan for `skills/` |
| `make bench` | full benchmark suite (pre-push) |
| `make eval` | LLM context-effectiveness eval; needs `.env` (see `.env.example`) |

Skill prose rule: SKILL.md prose uses no explanatory parentheses and no filler
words; Vale enforces it via `make skill-check`.

## Invariants — do not break

1. **Zero module dependencies.** Standard library only; `go.mod` stays dependency-free.
   `gopls` is an external binary on PATH, not a module dependency.
2. **Deterministic output.** Same tree in, byte-identical output out. Sort maps before
   rendering; never iterate a map in render order. Mermaid mode is tested for byte-identity.
3. **Stable output contract.** The markdown/JSON formats are consumed by the Hermes skill
   and the eval tool; `TestMarkdownGolden` pins the markdown. Update it deliberately,
   and keep new formats additive.
4. **Read-only.** symtree inspects via `go/ast`; it must never build, run, write, or modify
   the analyzed code. LSP modes only index and answer queries — still no building or running.
5. **English** for code, comments, and CLI strings.

## Tests and fixtures

- Run tests with the race detector: `go test -race ./...`
- The golden fixture lives in `bench/testdata/fixture`; regenerate it with
  `go run ./bench/genfixture -out bench/testdata/fixture` (or `make fixture`).
- For output-preserving refactors, fingerprint every output mode (md5 per mode on the
  fixed fixture, normalizing the `_generated` timestamp header) before and after;
  golden tests alone are not evidence.

## Submitting changes

- One atomic goal per commit.
- Never bypass hooks with `git --no-verify`.
- Keep `go.mod` dependency-free.