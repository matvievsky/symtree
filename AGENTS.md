# AGENTS.md — working in the symtree repo

Guidance for coding agents (and humans) working on this repository. symtree is a
read-only Go codebase mapper: `go/ast` in, markdown / JSON / mermaid out. It
never builds, runs, or modifies the code it analyzes.

## Explore first, read later

**Hard rule:** never explore this repo with `find`, `ls -R`, or bulk `.go` file
reads. symtree maps this very repo — dogfood it:

```
go build -o /tmp/symtree ./cmd/symtree
/tmp/symtree -pkgs .                  # package map: where is what
/tmp/symtree -pkg internal/symtree .  # brief-sized slice of one package
/tmp/symtree -callers .               # who calls X (reverse index)
/tmp/symtree -mermaid .               # call graph as a diagram
```

Cache it once (`> out/symtree.md`) and grep it instead of re-reading files. If a
slice runs past ~300 lines, narrow it with `-pkg` rather than reading it whole.

## Task → Command

- Understand structure → `symtree .`
- Package map → `symtree -pkgs .`
- Slice one package → `symtree -pkg internal/symtree .`
- What calls X → `symtree -callers .`
- Call graph diagram → `symtree -mermaid .`
- Find unfinished work → `symtree . | grep STUB`

## Develop

Gates, in order — all must pass before a commit is worth pushing:

```
make fmt         # gofmt
make vet         # go vet
make test        # go test ./...
make bench-fast  # quick benchmark subset (also the pre-commit hook)
```

- Git hooks (`make hooks`): pre-commit runs `make bench-fast`, pre-push runs the
  full `make bench`. Do not bypass them.
- `make eval` runs the LLM context-effectiveness eval (needs `.env`; see
  `.env.example`). It uses the dedicated call-graph corpus — the bench fixture
  has no resolvable call edges.

## Invariants — do not break

- **Zero module dependencies.** Standard library only. No new third-party
  imports; `go.mod` stays dependency-free.
- **Deterministic output.** Same tree in, byte-identical output out. Sort maps
  before rendering; never iterate a map in render order. Mermaid mode is tested
  for byte-identity across runs.
- **Stable output contract.** The markdown / JSON formats are consumed by the
  Hermes skill and the eval harness. `TestMarkdownGolden` pins the markdown;
  update it deliberately and keep new formats additive.
- **Read-only.** symtree inspects via `go/ast`; it must never build, run, write,
  or modify the analyzed code.
- **English** for code, comments, and CLI strings.
