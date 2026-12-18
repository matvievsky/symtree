// Package bench holds symtree's effectiveness benchmarks: extraction
// throughput and memory, output compression, and symbol-coverage correctness
// against the checked-in fixture (bench/testdata/fixture, regenerated with
// "make fixture").
//
// Run with:
//
//	make bench        # full suite (pre-push hook)
//	make bench-fast   # quick subset (pre-commit hook)
//
// Set SYMTREE_BENCH_DIR to point the throughput and compression benchmarks
// at a larger codebase instead of the fixture. Coverage always runs against
// the fixture, which carries the symbol manifest.
package bench

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/matvievsky/symtree/internal/symtree"
)

const fixture = "testdata/fixture"

// target returns the directory to benchmark: the fixture unless
// SYMTREE_BENCH_DIR overrides it.
func target() string {
	if d := os.Getenv("SYMTREE_BENCH_DIR"); d != "" {
		return d
	}
	return fixture
}

type manifestSym struct {
	Pkg      string `json:"pkg"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Exported bool   `json:"exported"`
	File     string `json:"file"`
}

type manifest struct {
	Files   int           `json:"files"`
	Lines   int           `json:"lines"`
	Bytes   int           `json:"bytes"`
	Symbols []manifestSym `json:"symbols"`
}

func loadManifest(t *testing.T) manifest {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixture, "manifest.json"))
	if err != nil {
		t.Fatalf("load manifest (run 'make fixture' first): %v", err)
	}
	var m manifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatalf("parse manifest: %v", err)
	}
	return m
}

// scanStats returns file count, line count, and raw byte count for the
// directory as symtree would scan it.
func scanStats(tb testing.TB, dir string) (files, lines, rawBytes int) {
	tb.Helper()
	sources, _, err := symtree.Scan(dir, symtree.Options{})
	if err != nil {
		tb.Fatalf("scan %s: %v", dir, err)
	}
	for _, s := range sources {
		files++
		lines += strings.Count(string(s.Code), "\n") + 1
		rawBytes += len(s.Code)
	}
	if files == 0 {
		tb.Fatalf("no Go sources found in %s", dir)
	}
	return files, lines, rawBytes
}

// BenchmarkExtract measures extraction throughput and memory. MB/s comes
// from SetBytes; lines/s and files/s are reported explicitly.
func BenchmarkExtract(b *testing.B) {
	dir := target()
	files, lines, rawBytes := scanStats(b, dir)
	b.SetBytes(int64(rawBytes))
	b.ReportAllocs()
	b.ResetTimer()
	start := time.Now()
	for i := 0; i < b.N; i++ {
		tree, err := symtree.Extract(dir, symtree.Options{})
		if err != nil {
			b.Fatal(err)
		}
		if tree.Total() == 0 {
			b.Fatal("no symbols extracted")
		}
	}
	elapsed := time.Since(start).Seconds()
	n := float64(b.N)
	b.ReportMetric(float64(lines)*n/elapsed, "lines/s")
	b.ReportMetric(float64(files)*n/elapsed, "files/s")
}

// BenchmarkCompression runs the full pipeline (scan + extract + render) and
// reports how many times smaller symtree's markdown output is than the raw
// source it summarizes.
func BenchmarkCompression(b *testing.B) {
	dir := target()
	_, _, rawBytes := scanStats(b, dir)
	tree, err := symtree.Extract(dir, symtree.Options{})
	if err != nil {
		b.Fatal(err)
	}
	var probe bytes.Buffer
	tree.Markdown(&probe)
	if probe.Len() == 0 {
		b.Fatal("empty markdown output")
	}
	ratio := float64(rawBytes) / float64(probe.Len())
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		tree, err := symtree.Extract(dir, symtree.Options{})
		if err != nil {
			b.Fatal(err)
		}
		var buf bytes.Buffer
		tree.Markdown(&buf)
	}
	b.ReportMetric(ratio, "x-smaller")
}

// TestSymbolCoverage checks that extraction finds every symbol declared in
// the fixture manifest, with the right exported flag, and that symbols from
// skipped directories never leak into the output.
func TestSymbolCoverage(t *testing.T) {
	m := loadManifest(t)
	tree, err := symtree.Extract(fixture, symtree.Options{IncludeTests: true})
	if err != nil {
		t.Fatal(err)
	}
	type key struct{ pkg, kind, name, file string }
	have := map[key]symtree.Symbol{}
	for _, p := range tree.Packages {
		for _, s := range p.Symbols {
			have[key{p.Path, s.Kind, s.Name, s.File}] = s
		}
	}
	missing := 0
	for _, want := range m.Symbols {
		k := key{want.Pkg, want.Kind, want.Name, want.File}
		got, ok := have[k]
		if !ok {
			t.Errorf("missing symbol: %s %s %s (%s)", want.Kind, want.Name, want.Pkg, want.File)
			missing++
			continue
		}
		if want.Exported != got.Exported {
			t.Errorf("exported flag mismatch for %s.%s: manifest=%v tree=%v", want.Pkg, want.Name, want.Exported, got.Exported)
			missing++
		}
	}
	found := len(m.Symbols) - missing
	t.Logf("symbol coverage: %.2f%% (%d/%d)", 100*float64(found)/float64(len(m.Symbols)), found, len(m.Symbols))
	if missing > 0 {
		t.Fatalf("%d symbols missing or mismatched", missing)
	}

	// Decoys in skipped directories must never appear.
	decoys := map[string]bool{"DecoyVendor": false, "DecoyNodeModules": false, "DecoyHidden": false, "DecoyPrivate": false, "DecoyTestdata": false}
	for _, p := range tree.Packages {
		for _, s := range p.Symbols {
			if _, ok := decoys[s.Name]; ok {
				t.Errorf("decoy symbol %q leaked from a skipped directory", s.Name)
			}
		}
	}
}

// TestMemoryFootprint reports the heap retained by one extraction of the
// fixture. Informational: it logs the number rather than asserting a bound,
// since heap accounting varies with GC timing.
func TestMemoryFootprint(t *testing.T) {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	tree, err := symtree.Extract(fixture, symtree.Options{})
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	_ = tree
	retained := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	t.Logf("retained heap after one extraction: %.1f KiB (TotalAlloc delta: %.1f MiB)",
		float64(retained)/1024, float64(after.TotalAlloc-before.TotalAlloc)/(1<<20))
}
