// Command genfixture regenerates the deterministic fixture codebase used by
// symtree's benchmarks and by the LLM evaluation harness (cmd/symtree-eval).
//
// The fixture is checked in under bench/testdata/fixture; this generator is
// its source of truth. Output is fully deterministic: no timestamps, no wall
// clock, and randomness comes only from a fixed-seed linear congruential
// generator. Every generated file is run through go/format before writing, so
// the whole fixture stays gofmt-clean.
//
// Along with the sources the generator writes manifest.json, listing every
// symbol it declared (package, kind, name, exported flag, file). The coverage
// benchmarks compare symtree's extraction against that manifest.
//
// Usage (from the repository root):
//
//	go run ./bench/genfixture -out bench/testdata/fixture
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// sym is one manifest entry: a symbol the fixture declares.
type sym struct {
	Pkg      string `json:"pkg"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Exported bool   `json:"exported"`
	File     string `json:"file"`
}

// manifest is the fixture's symbol inventory.
type manifest struct {
	Files   int   `json:"files"`
	Lines   int   `json:"lines"`
	Bytes   int   `json:"bytes"`
	Symbols []sym `json:"symbols"`
}

// rng is a small deterministic linear congruential generator.
type rng struct{ s uint64 }

func newRng(seed uint64) *rng { return &rng{s: seed*2862933555777941757 + 3037000493} }

func (r *rng) next() uint64 {
	r.s = r.s*6364136223846793005 + 1442695040888963407
	return r.s >> 33
}

func (r *rng) intn(n int) int { return int(r.next() % uint64(n)) }

func (r *rng) pick(ss []string) string { return ss[r.intn(len(ss))] }

func (r *rng) chance(pct int) bool { return r.intn(100) < pct }

var (
	adj  = []string{"Active", "Batch", "Cached", "Durable", "Edge", "Fast", "Global", "Inner", "Lazy", "Main", "Nested", "Outer", "Primary", "Quick", "Remote", "Shared", "User", "Valid", "Wide"}
	noun = []string{"Record", "Entry", "Config", "Options", "State", "Snapshot", "Item", "Cache", "Index", "Ledger", "Queue", "Token", "Window", "Batch", "Store"}

	funcVerbs = []string{"Load", "Save", "Index", "Scan", "Flush", "Resolve", "Compact", "Refresh", "Validate", "Export", "Merge", "Split"}
	funcNouns = []string{"Items", "State", "Config", "Records", "Snapshots", "Entries", "Keys", "Batches", "Tokens", "Windows"}

	methodVerbs = []string{"Get", "Put", "Delete", "Watch", "List", "Sync", "Flush", "Resolve"}

	pkgNames = []string{"account", "billing", "cache", "catalog", "config", "event", "graph", "ledger", "mail", "notify", "search", "sync", "audit", "buffer", "cluster", "delta"}

	// docComments are deterministic one-line doc templates, picked per
	// declaration. Real code carries comments; comments are exactly the kind
	// of content symtree compresses away, so the fixture must have them.
	structDocs = []string{
		"groups related state and behaves as a unit.",
		"is the primary record type for the package.",
		"holds per-request scratch space.",
		"wraps the underlying resources behind a stable API.",
	}
	ifaceDocs = []string{
		"is the contract every implementation must satisfy.",
		"abstracts the channel used by callers.",
		"defines the minimal surface the scheduler needs.",
	}
	funcDocs = []string{
		"applies the standard preparation step before processing.",
		"validates its inputs and returns early on empty work.",
		"is a stable helper; do not change the signature lightly.",
		"collects per-key statistics into the returned slice.",
		"merges pending state and flushes it downstream.",
	}
	methodDocs = []string{
		"updates the receiver in place.",
		"is a read-only accessor.",
		"forwards to the embedded implementation.",
	}
)

func isExported(name string) bool {
	return name != "" && name[0] >= 'A' && name[0] <= 'Z'
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// gen writes fixture files and accumulates the manifest.
type gen struct {
	out string
	mu  manifest
}

// writeFile formats content, writes it under out/relDir/fileName, and records
// its symbols (with File set to fileName) in the manifest.
func (g *gen) writeFile(relDir, fileName, pkgName, content string, syms []sym) error {
	src, err := format.Source([]byte(content))
	if err != nil {
		return fmt.Errorf("%s/%s: format: %w", relDir, fileName, err)
	}
	dir := filepath.Join(g.out, relDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, fileName)
	if err := os.WriteFile(path, src, 0o644); err != nil {
		return err
	}
	g.mu.Files++
	g.mu.Lines += strings.Count(string(src), "\n") + 1
	g.mu.Bytes += len(src)
	rel := fileName
	if relDir != "." {
		rel = filepath.Join(relDir, fileName)
	}
	for i := range syms {
		syms[i].Pkg = pkgName
		syms[i].File = rel
		g.mu.Symbols = append(g.mu.Symbols, syms[i])
	}
	return nil
}

// writeRaw writes content verbatim (used for decoys and non-Go files).
func (g *gen) writeRaw(relPath, content string) error {
	path := filepath.Join(g.out, relPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// --- declaration builders -------------------------------------------------

func genStruct(r *rng, name string) (string, sym, string) {
	var b strings.Builder
	fmt.Fprintf(&b, "// %s %s\n", name, r.pick(structDocs))
	fmt.Fprintf(&b, "type %s struct {\n", name)
	nfields := 2 + r.intn(4)
	fieldNames := []string{"Name", "Value", "Count", "Enabled", "Ratio", "Labels", "Payload", "Offset", "Size", "Version"}
	start := r.intn(len(fieldNames))
	for i := 0; i < nfields; i++ {
		fname := lowerFirst(fieldNames[(start+i)%len(fieldNames)])
		ftype := r.pick([]string{"string", "int", "int64", "bool", "float64", "[]string", "map[string]int", "[]byte"})
		fmt.Fprintf(&b, "\t%s %s\n", fname, ftype)
	}
	b.WriteString("}\n\n")
	return b.String(), sym{Kind: "struct", Name: name, Exported: isExported(name)}, name
}

func genInterface(r *rng, name string) (string, sym) {
	var b strings.Builder
	fmt.Fprintf(&b, "// %s %s\n", name, r.pick(ifaceDocs))
	fmt.Fprintf(&b, "type %s interface {\n", name)
	n := 1 + r.intn(3)
	for i := 0; i < n; i++ {
		m := r.pick(methodVerbs) + r.pick(funcNouns)
		fmt.Fprintf(&b, "\t%s(key string, value []byte) error\n", lowerFirst(m))
	}
	b.WriteString("}\n\n")
	return b.String(), sym{Kind: "interface", Name: name, Exported: isExported(name)}
}

// genFunc builds one function. stub selects a stub flavour ("", "panic",
// "todo-comment"); parameters and body stay consistent.
func genFunc(r *rng, name string, stub string) (string, sym) {
	s := sym{Kind: "func", Name: name, Exported: isExported(name)}
	params := ""
	switch r.intn(4) {
	case 0:
		params = "count int"
	case 1:
		params = "prefix string"
	case 2:
		params = "count int, prefix string"
	case 3:
		params = "labels map[string]int"
	}
	hasCount := strings.Contains(params, "count")
	hasPrefix := strings.Contains(params, "prefix")
	hasLabels := strings.Contains(params, "labels")

	switch stub {
	case "panic":
		return fmt.Sprintf("func %s(%s) {\n	panic(%q)\n}\n\n", name, params, name+" not implemented"), s
	case "todo-comment":
		return fmt.Sprintf("// TODO: implement %s properly.\nfunc %s(%s) int {\n\treturn 0\n}\n\n", name, name, params), s
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "// %s %s\n", name, r.pick(funcDocs))
	switch r.intn(3) {
	case 0:
		fmt.Fprintf(&sb, "func %s(%s) ([]string, error) {\n", name, params)
		var conds []string
		if hasCount {
			conds = append(conds, "count <= 0")
		}
		if hasPrefix {
			conds = append(conds, `prefix == ""`)
		}
		if hasLabels {
			conds = append(conds, "labels == nil")
		}
		if len(conds) > 0 {
			fmt.Fprintf(&sb, "\tif %s {\n\t\treturn nil, nil\n\t}\n", strings.Join(conds, " && "))
		}
		sb.WriteString("\tout := make([]string, 0, 4)\n\treturn out, nil\n}\n\n")
	case 1:
		fmt.Fprintf(&sb, "func %s(%s) int {\n", name, params)
		sb.WriteString("\ttotal := 0\n")
		if hasCount {
			sb.WriteString("\ttotal += count\n")
		}
		if hasPrefix {
			sb.WriteString("\ttotal += len(prefix)\n")
		}
		if hasLabels {
			sb.WriteString("\ttotal += len(labels)\n")
		}
		sb.WriteString("\treturn total\n}\n\n")
	default:
		fmt.Fprintf(&sb, "func %s(%s) string {\n", name, params)
		if hasCount {
			sb.WriteString("\tif count <= 0 {\n\t\treturn \"\"\n\t}\n")
		}
		sb.WriteString("\treturn \"done\"\n}\n\n")
	}
	return sb.String(), s
}

func genMethod(r *rng, recv, name string) (string, sym) {
	k := strings.ToLower(recv[:1])
	doc := fmt.Sprintf("// %s %s\n", name, r.pick(methodDocs))
	body := "	if count <= 0 {\n		return nil\n	}\n	return nil\n"
	sig := fmt.Sprintf("func (%s *%s) %s(count int) error", k, recv, name)
	return doc + sig + " {\n" + body + "}\n\n", sym{Kind: "method", Name: name, Exported: isExported(name)}
}

// --- generated packages -----------------------------------------------------

func (g *gen) genPackage(pi int) error {
	pkg := pkgNames[pi]
	r := newRng(uint64(pi) + 1)
	usedTypes := map[string]bool{}
	usedFuncs := map[string]bool{}

	typeName := func() string {
		for {
			n := r.pick(adj) + r.pick(noun)
			if !usedTypes[n] {
				usedTypes[n] = true
				return n
			}
		}
	}
	funcName := func() string {
		for {
			n := r.pick(funcVerbs) + r.pick(funcNouns)
			if !usedFuncs[n] {
				usedFuncs[n] = true
				return n
			}
		}
	}

	// base.go: types + functions + one method.
	var b strings.Builder
	b.WriteString("package " + pkg + "\n\n")
	var syms []sym
	st, s, recv := genStruct(r, typeName())
	b.WriteString(st)
	syms = append(syms, s)
	if r.chance(50) {
		it, is := genInterface(r, typeName()+"Store")
		b.WriteString(it)
		syms = append(syms, is)
	}
	for i := 0; i < 3+r.intn(3); i++ {
		f, fs := genFunc(r, funcName(), "")
		b.WriteString(f)
		syms = append(syms, fs)
	}
	m, ms := genMethod(r, recv, funcName())
	b.WriteString(m)
	syms = append(syms, ms)
	if err := g.writeFile(pkg, pkg+".go", pkg, b.String(), syms); err != nil {
		return err
	}

	// service.go: another struct, a small interface, functions and methods.
	b.Reset()
	b.WriteString("package " + pkg + "\n\n")
	syms = nil
	st, s, recv = genStruct(r, typeName())
	b.WriteString(st)
	syms = append(syms, s)
	it, is := genInterface(r, typeName()+"Notifier")
	b.WriteString(it)
	syms = append(syms, is)
	for i := 0; i < 2+r.intn(3); i++ {
		f, fs := genFunc(r, funcName(), "")
		b.WriteString(f)
		syms = append(syms, fs)
	}
	for i := 0; i < 1+r.intn(2); i++ {
		m, ms := genMethod(r, recv, funcName())
		b.WriteString(m)
		syms = append(syms, ms)
	}
	if err := g.writeFile(pkg, "service.go", pkg, b.String(), syms); err != nil {
		return err
	}

	// Third file varies by package index.
	switch pi % 3 {
	case 0:
		b.Reset()
		b.WriteString("package " + pkg + "\n\n")
		syms = nil
		it, is := genInterface(r, typeName()+"Loader")
		b.WriteString(it)
		syms = append(syms, is)
		for i := 0; i < 2; i++ {
			f, fs := genFunc(r, funcName(), "")
			b.WriteString(f)
			syms = append(syms, fs)
		}
		if err := g.writeFile(pkg, "store.go", pkg, b.String(), syms); err != nil {
			return err
		}
	case 1:
		b.Reset()
		b.WriteString("//go:build linux\n// +build linux\n\npackage " + pkg + "\n\n")
		syms = nil
		f, fs := genFunc(r, funcName(), "")
		b.WriteString(f)
		syms = append(syms, fs)
		if err := g.writeFile(pkg, "platform.go", pkg, b.String(), syms); err != nil {
			return err
		}
	case 2:
		b.Reset()
		b.WriteString("package " + pkg + "\n\n")
		syms = nil
		for i := 0; i < 3; i++ {
			stub := "panic"
			if i == 1 {
				stub = "todo-comment"
			}
			f, fs := genFunc(r, funcName(), stub)
			b.WriteString(f)
			syms = append(syms, fs)
		}
		if err := g.writeFile(pkg, "stubs.go", pkg, b.String(), syms); err != nil {
			return err
		}
	}
	return nil
}

// --- hand-written special packages -----------------------------------------
//
// These carry the fixed symbols the LLM eval harness asks about. Keep them in
// sync with the question set in cmd/symtree-eval/main.go.

const storePkg = `// Package store defines the storage contract used across the fixture.
package store

import (
	"context"
	"io"
	"sync"
)

// Store is the canonical storage contract for the fixture.
type Store interface {
	Get(ctx context.Context, key string) ([]byte, error)
	Put(ctx context.Context, key string, value []byte) error
	Delete(ctx context.Context, key string) error
	Watch(ctx context.Context, prefix string) (<-chan string, error)
	io.Closer
}

// MemStore is an in-memory Store implementation.
type MemStore struct {
	mu   sync.RWMutex
	data map[string][]byte
	ttl  int
}

// NewMemStore builds an empty MemStore with the given TTL in seconds.
func NewMemStore(ttl int) *MemStore {
	return &MemStore{data: map[string][]byte{}, ttl: ttl}
}

// Get returns the value stored under key.
func (m *MemStore) Get(ctx context.Context, key string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v, ok := m.data[key]
	if !ok {
		return nil, nil
	}
	return v, nil
}

// Put stores value under key.
func (m *MemStore) Put(ctx context.Context, key string, value []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[key] = value
	return nil
}

// Delete removes key from the store.
func (m *MemStore) Delete(ctx context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.data, key)
	return nil
}

// Watch returns a channel that receives key names.
func (m *MemStore) Watch(ctx context.Context, prefix string) (<-chan string, error) {
	ch := make(chan string, 8)
	close(ch)
	return ch, nil
}

// Close releases store resources.
func (m *MemStore) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data = map[string][]byte{}
	return nil
}
`

const storeTestFile = `package store

import (
	"context"
	"testing"
)

func TestMemStoreRoundTrip(t *testing.T) {
	s := NewMemStore(60)
	ctx := context.Background()
	if err := s.Put(ctx, "k", []byte("v")); err != nil {
		t.Fatal(err)
	}
	v, err := s.Get(ctx, "k")
	if err != nil {
		t.Fatal(err)
	}
	if string(v) != "v" {
		t.Fatalf("got %q, want %q", v, "v")
	}
}
`

const registryPkg = `// Package registry tracks registered components by name.
package registry

import (
	"fmt"
	"sort"
)

// Options configures a Registry.
type Options struct {
	Workers int
	Prefix  string
	Strict  bool
}

// Registry holds named component targets.
type Registry struct {
	opts   Options
	items  map[string]string
	closed bool
}

// NewRegistry builds a Registry. It fails when workers is not positive.
func NewRegistry(opts Options, workers int) (*Registry, error) {
	if workers <= 0 {
		return nil, fmt.Errorf("registry: workers must be positive, got %d", workers)
	}
	return &Registry{opts: opts, items: map[string]string{}}, nil
}

// Add registers target under name.
func (r *Registry) Add(name, target string) error {
	if r.closed {
		return fmt.Errorf("registry: closed")
	}
	if _, dup := r.items[name]; dup && r.opts.Strict {
		return fmt.Errorf("registry: duplicate name %q", name)
	}
	r.items[name] = target
	return nil
}

// Len reports how many components are registered.
func (r *Registry) Len() int { return len(r.items) }

// Names returns the registered names in sorted order.
func (r *Registry) Names() []string {
	out := make([]string, 0, len(r.items))
	for n := range r.items {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
`

const registryTestFile = `package registry

import "testing"

func TestNewRegistryValidatesWorkers(t *testing.T) {
	if _, err := NewRegistry(Options{Workers: 0}, 0); err == nil {
		t.Fatal("expected error for non-positive workers")
	}
}
`

const compatPkg = `// Package compat provides legacy compatibility shims. Some functions are
// declared without bodies and backed by assembly elsewhere.
package compat

// LegacySync synchronizes legacy directories. Backed by assembly.
func LegacySync(dir string) error

// LegacyFlush flushes legacy buffers. Backed by assembly.
func LegacyFlush(fd int) error
`

const utilPkg = `// Package util holds small helpers, including known stubs used by the
// evaluation harness.
package util

import (
	"errors"
	"fmt"
)

// CrashOnEmpty panics when items is empty.
func CrashOnEmpty(items []string) {
	if len(items) == 0 {
		panic("util: CrashOnEmpty called with empty items")
	}
}

// RemoteFlush is not implemented yet.
func RemoteFlush(addr string) error {
	return errors.New("not implemented: RemoteFlush")
}

// PartialIndex ignores most keys for now.
func PartialIndex(keys []string) error {
	return fmt.Errorf("todo: PartialIndex ignoring %d keys", len(keys))
}

// SumSquares returns the sum of squares up to n.
func SumSquares(n int) int {
	total := 0
	for i := 1; i <= n; i++ {
		total += i * i
	}
	return total
}
`

const miscPkg = `// Package misc contains scattered helpers.
package misc

// TODO: implement SumSquares efficiently.
func SumSquares(n int) int {
	return 0
}

// ClampInt bounds n between lo and hi.
func ClampInt(n, lo, hi int) int {
	if n < lo {
		return lo
	}
	if n > hi {
		return hi
	}
	return n
}
`

const rootPkg = `// Package fixture is the root package of the benchmark fixture codebase.
package fixture

// Version reports the fixture version.
func Version() string { return "1.0.0" }
`

const legacyPkg = `// Package legacy holds declarations backed by unsupported toolchains.
package legacy

// ScanLegacy walks a legacy tree.
func ScanLegacy(root string) ([]string, error) {
	panic("ScanLegacy not implemented")
}

// RebuildLegacy rebuilds legacy indices.
func RebuildLegacy(root string) error {
	panic("RebuildLegacy not implemented")
}
`

const decoyVendor = `package legacy

// DecoyVendor must never appear in symtree output.
func DecoyVendor() string { return "vendor" }
`

const decoyNodeModules = `package pkg

// DecoyNodeModules must never appear in symtree output.
func DecoyNodeModules() string { return "node_modules" }
`

const decoyHidden = `package hidden

// DecoyHidden must never appear in symtree output.
func DecoyHidden() string { return "hidden" }
`

const decoyPrivate = `package priv

// DecoyPrivate must never appear in symtree output.
func DecoyPrivate() string { return "private" }
`

const decoyTestdata = `package td

// DecoyTestdata must never appear in symtree output.
func DecoyTestdata() string { return "testdata" }
`

func main() {
	out := flag.String("out", "bench/testdata/fixture", "output directory (recreated)")
	flag.Parse()

	if err := os.RemoveAll(*out); err != nil {
		fmt.Fprintln(os.Stderr, "genfixture: remove:", err)
		os.Exit(1)
	}
	if err := os.MkdirAll(*out, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "genfixture:", err)
		os.Exit(1)
	}
	g := &gen{out: *out}

	for pi := range pkgNames {
		if err := g.genPackage(pi); err != nil {
			fmt.Fprintln(os.Stderr, "genfixture:", err)
			os.Exit(1)
		}
	}

	specials := []struct {
		dir, file, pkg, content string
		syms                    []sym
	}{
		{"store", "store.go", "store", storePkg, []sym{
			{Kind: "interface", Name: "Store", Exported: true},
			{Kind: "struct", Name: "MemStore", Exported: true},
			{Kind: "func", Name: "NewMemStore", Exported: true},
			{Kind: "method", Name: "Get", Exported: true},
			{Kind: "method", Name: "Put", Exported: true},
			{Kind: "method", Name: "Delete", Exported: true},
			{Kind: "method", Name: "Watch", Exported: true},
			{Kind: "method", Name: "Close", Exported: true},
		}},
		{"store", "store_test.go", "store", storeTestFile, []sym{
			{Kind: "func", Name: "TestMemStoreRoundTrip", Exported: true},
		}},
		{"registry", "registry.go", "registry", registryPkg, []sym{
			{Kind: "struct", Name: "Options", Exported: true},
			{Kind: "struct", Name: "Registry", Exported: true},
			{Kind: "func", Name: "NewRegistry", Exported: true},
			{Kind: "method", Name: "Add", Exported: true},
			{Kind: "method", Name: "Len", Exported: true},
			{Kind: "method", Name: "Names", Exported: true},
		}},
		{"registry", "registry_test.go", "registry", registryTestFile, []sym{
			{Kind: "func", Name: "TestNewRegistryValidatesWorkers", Exported: true},
		}},
		{"compat", "compat_asm.go", "compat", compatPkg, []sym{
			{Kind: "func", Name: "LegacySync", Exported: true},
			{Kind: "func", Name: "LegacyFlush", Exported: true},
		}},
		{"util", "util.go", "util", utilPkg, []sym{
			{Kind: "func", Name: "CrashOnEmpty", Exported: true},
			{Kind: "func", Name: "RemoteFlush", Exported: true},
			{Kind: "func", Name: "PartialIndex", Exported: true},
			{Kind: "func", Name: "SumSquares", Exported: true},
		}},
		{"misc", "misc.go", "misc", miscPkg, []sym{
			{Kind: "func", Name: "SumSquares", Exported: true},
			{Kind: "func", Name: "ClampInt", Exported: true},
		}},
		{".", "doc.go", "fixture", rootPkg, []sym{
			{Kind: "func", Name: "Version", Exported: true},
		}},
		{"legacy", "legacy_unsupported.go", "legacy", legacyPkg, []sym{
			{Kind: "func", Name: "ScanLegacy", Exported: true},
			{Kind: "func", Name: "RebuildLegacy", Exported: true},
		}},
	}
	for _, s := range specials {
		if err := g.writeFile(s.dir, s.file, s.pkg, s.content, s.syms); err != nil {
			fmt.Fprintln(os.Stderr, "genfixture:", err)
			os.Exit(1)
		}
	}

	// Decoy directories that symtree must skip (not in the manifest).
	decoys := []struct{ rel, content string }{
		{"vendor/legacy/legacy.go", decoyVendor},
		{"node_modules/pkg/pkg.go", decoyNodeModules},
		{".hidden/h/h.go", decoyHidden},
		{"_private/p/p.go", decoyPrivate},
		{"testdata/td/td.go", decoyTestdata},
	}
	for _, d := range decoys {
		if err := g.writeRaw(d.rel, d.content); err != nil {
			fmt.Fprintln(os.Stderr, "genfixture:", err)
			os.Exit(1)
		}
	}
	if err := g.writeRaw("README.md", "# Fixture\n\nDeterministic fixture codebase for symtree benchmarks. Generated by bench/genfixture; do not edit by hand.\n"); err != nil {
		fmt.Fprintln(os.Stderr, "genfixture:", err)
		os.Exit(1)
	}

	sort.SliceStable(g.mu.Symbols, func(i, j int) bool {
		a, b := g.mu.Symbols[i], g.mu.Symbols[j]
		if a.Pkg != b.Pkg {
			return a.Pkg < b.Pkg
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.Name < b.Name
	})
	data, err := json.MarshalIndent(g.mu, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "genfixture:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(filepath.Join(*out, "manifest.json"), data, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "genfixture:", err)
		os.Exit(1)
	}
	fmt.Printf("fixture: %d files, %d lines, %d bytes, %d symbols -> %s\n",
		g.mu.Files, g.mu.Lines, g.mu.Bytes, len(g.mu.Symbols), *out)
}
