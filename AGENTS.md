# AGENTS.md — working in the symtree repo

Guidance for coding agents (and humans) working on this repository. symtree is a
read-only codebase mapper: AST extraction in, markdown / JSON / YAML / mermaid out. It
never builds, runs, or modifies the code it analyzes. LSP navigation (`-impl`,
`-refs`, `-warmup`) shells out to the language server as a read-only analyzer, falling back
to the AST extractor when it is missing; every other mode is AST-only.

**Languages:** two extractors are implemented today — `go` (AST extraction,
symbol resolution, and LSP navigation) and `proto` (extraction and `-def`
only, no LSP navigation, no `-calls` resolution, `-tests` is a no-op). The
language-server registry also carries specs for `java`, `js`, `kotlin`,
`python`, and `ts`, but no extractors for them. The design is
language-agnostic at the interface level.

## Explore first, read later

**Hard rule:** never explore this repo with `find`, `ls -R`, or bulk source-file
reads. symtree maps this very repo — dogfood it:

```
go build -o /tmp/symtree ./cmd/symtree
/tmp/symtree -deps .                  # package map: where is what
/tmp/symtree -deps internal/symtree . # brief-sized slice of one package
/tmp/symtree -callers .               # who calls X (reverse index)
/tmp/symtree -out mermaid .           # call graph as a diagram
```

Cache it once (`> out/symtree.md`) and grep it instead of re-reading files. If a
slice runs past ~300 lines, narrow it with `-deps` rather than reading it whole.

## Task → Command

- Understand structure → `symtree .`
- Package map → `symtree -deps .`
- Slice one package → `symtree -deps internal/symtree .`
- What calls X → `symtree -callers .`
- Call graph diagram → `symtree -out mermaid .`
- Read one declaration exactly → `symtree -def Symbol .` — instead of
  `cat`/`sed` on the file
- What implements interface X → `symtree -impl X .` (language-server-backed, AST
  fallback) — instead of grepping for the type name
- Where is X used → `symtree -refs X .` (language-server-backed, AST fallback) —
  instead of grep; includes interface-typed call sites
- Warm the language-server index at session start → `symtree -warmup .`
- Find unfinished work → `symtree . | grep STUB`

## Develop

Gates, in order — all must pass before a commit is worth pushing:

```
make fmt         # gofmt
make vet         # go vet
make test        # go test ./...
make bench-fast  # quick benchmark subset (also the pre-commit hook)
make skill-check # Vale prose lint + SkillShield scan for skills/
```

SKILL.md prose — no explanatory parentheses, no filler words; run
`make skill-check` when changing skills.

- Git hooks (`make hooks`): pre-commit runs `make bench-fast` and
  `make skill-check`, pre-push runs the full `make bench`. Do not bypass them.
- `make eval` runs the LLM context-effectiveness eval (needs `.env`; see
  `.env.example`). It uses the dedicated call-graph corpus — the bench fixture
  has no resolvable call edges.

## Invariants — do not break

- **Zero module dependencies.** Standard library only. No new third-party
  imports; `go.mod` stays dependency-free. The language server is an external binary on
  PATH, not a module dependency.
- **Deterministic output.** Same tree in, byte-identical output out. Sort maps
  before rendering; never iterate a map in render order. Mermaid mode is tested
  for byte-identity across runs.
- **Stable output contract.** The markdown / JSON formats are consumed by the
  Hermes skill and the eval tool. `TestMarkdownGolden` pins the markdown;
  update it deliberately and keep new formats additive.
- **Read-only.** symtree inspects via the AST extractor; it must never build, run, write,
  or modify the analyzed code. LSP modes spawn the language server, which only indexes and
  answers queries — still no building or running of the analyzed code.
- **English** for code, comments, and CLI strings.
