# symtree — build, test, benchmark, and git hooks.
#
# Benchmarks and skill checks are wired into git hooks via `make hooks`:
#   pre-commit -> make bench-fast + skill-check
#   pre-push   -> make bench       (full suite)

GO      ?= go
BIN     := bin
PKG     := ./...
BENCH   := ./bench
FIXTURE := bench/testdata/fixture
CORPUS  := eval/testdata/corpus

# Build-time version stamp for cmd/symtree: the current git tag when the
# tree is tagged, otherwise the short hash ("dev" outside a git tree).
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/matvievsky/symtree/internal/version.Version=$(VERSION)

.PHONY: all build test bench bench-fast skill-check hooks fixture eval fmt vet clean

all: build

## build: compile cmd/symtree and cmd/symtree-eval into bin/
build:
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN)/symtree ./cmd/symtree
	$(GO) build -ldflags "$(LDFLAGS)" -o $(BIN)/symtree-eval ./cmd/symtree-eval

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

## skill-check: Vale prose lint + SkillShield scan for skills/.
## Both tools are optional locally: a missing one warns and skips (exit 0).
## In CI (CI=true) a missing tool is an error. The other check still runs.
skill-check:
	@if command -v vale >/dev/null 2>&1; then \
		vale skills/; \
	elif [ "$$CI" = "true" ]; then \
		echo "ERROR: vale not in PATH but CI=true" >&2; \
		exit 1; \
	else \
		echo "WARN: vale not in PATH, skipping"; \
	fi
	@if command -v uvx >/dev/null 2>&1; then \
		uvx skillshield@latest scan skills/symtree --fail-on medium; \
	elif [ "$$CI" = "true" ]; then \
		echo "ERROR: uvx not in PATH but CI=true" >&2; \
		exit 1; \
	else \
		echo "WARN: skillshield not in PATH, skipping"; \
	fi

## eval: LLM context-effectiveness eval (needs .env; see .env.example).
## Runs against the dedicated call-graph corpus; the bench fixture has no
## resolvable call edges.
eval:
	$(GO) run ./cmd/symtree-eval -env .env -dir $(CORPUS)

## hooks: install git pre-commit/pre-push hooks that run the benchmarks
hooks:
	git config core.hooksPath .githooks
	chmod +x .githooks/pre-commit .githooks/pre-push
	@echo "hooks installed: pre-commit -> make bench-fast + skill-check, pre-push -> make bench"

## fmt: gofmt all sources
fmt:
	$(GO) fmt $(PKG)

## vet: go vet all packages
vet:
	$(GO) vet $(PKG)

## clean: remove build artifacts
clean:
	rm -rf $(BIN)