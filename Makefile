# symtree — build, test, benchmark, and git hooks.
#
# Benchmarks are wired into git hooks via `make hooks`:
#   pre-commit -> make bench-fast  (quick sanity subset)
#   pre-push   -> make bench       (full suite)

GO      ?= go
BIN     := bin
PKG     := ./...
BENCH   := ./bench
FIXTURE := bench/testdata/fixture
CORPUS  := eval/testdata/corpus

.PHONY: all build test bench bench-fast hooks fixture eval fmt vet clean

all: build

## build: compile cmd/symtree and cmd/symtree-eval into bin/
build:
	$(GO) build -o $(BIN)/symtree ./cmd/symtree
	$(GO) build -o $(BIN)/symtree-eval ./cmd/symtree-eval

## test: run unit tests
test:
	$(GO) test $(PKG)

## fixture: regenerate the deterministic benchmark fixture
fixture:
	$(GO) run ./bench/genfixture -out $(FIXTURE)

## bench: full benchmark suite (also runs on pre-push via make hooks)
bench: fixture
	$(GO) test -run '^$$' -bench . -benchmem -timeout 20m $(BENCH)

## bench-fast: quick benchmark subset (runs on pre-commit via make hooks)
bench-fast: fixture
	$(GO) test -run 'TestSymbolCoverage' -bench 'BenchmarkExtract|BenchmarkCompression' -benchtime 100ms -benchmem $(BENCH)

## eval: LLM context-effectiveness eval (needs .env; see .env.example).
## Runs against the dedicated call-graph corpus; the bench fixture has no
## resolvable call edges.
eval:
	$(GO) run ./cmd/symtree-eval -env .env -dir $(CORPUS)

## hooks: install git pre-commit/pre-push hooks that run the benchmarks
hooks:
	git config core.hooksPath .githooks
	chmod +x .githooks/pre-commit .githooks/pre-push
	@echo "hooks installed: pre-commit -> make bench-fast, pre-push -> make bench"

## fmt: gofmt all sources
fmt:
	$(GO) fmt $(PKG)

## vet: go vet all packages
vet:
	$(GO) vet $(PKG)

## clean: remove build artifacts
clean:
	rm -rf $(BIN)