package extractor

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// fakeExtractor is a minimal Extractor implementation used by the registry
// tests.
type fakeExtractor struct {
	name string
	exts []string
}

var _ Extractor = (*fakeExtractor)(nil)

func (f *fakeExtractor) Name() string { return f.name }

func (f *fakeExtractor) Extensions() []string { return f.exts }

func (f *fakeExtractor) Extract(sources []Source, opts Options) (*Tree, error) {
	return nil, nil
}

func (f *fakeExtractor) ExtractDef(sources []Source, query string, opts Options) ([]Definition, error) {
	return nil, nil
}

// resetRegistry empties the process-wide registry. Tests in this file run
// sequentially, so resetting between cases is safe.
func resetRegistry() {
	byName = map[string]Extractor{}
	byExt = map[string]string{}
}

func TestRegisterAndLanguages(t *testing.T) {
	tests := []struct {
		name     string
		register []Extractor
		want     []string
	}{
		{
			name: "empty registry",
			want: []string{},
		},
		{
			name:     "single language",
			register: []Extractor{&fakeExtractor{name: "go", exts: []string{".go"}}},
			want:     []string{"go"},
		},
		{
			name: "names are sorted regardless of registration order",
			register: []Extractor{
				&fakeExtractor{name: "rust", exts: []string{".rs"}},
				&fakeExtractor{name: "go", exts: []string{".go"}},
				&fakeExtractor{name: "python", exts: []string{".py"}},
			},
			want: []string{"go", "python", "rust"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetRegistry()
			for _, e := range tt.register {
				Register(e)
			}
			got := Languages()
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Languages() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFor(t *testing.T) {
	goLang := &fakeExtractor{name: "go", exts: []string{".go"}}
	markdown := &fakeExtractor{name: "markdown", exts: []string{"MD"}}
	tests := []struct {
		name     string
		register []Extractor
		ext      string
		want     Extractor
		wantOK   bool
	}{
		{name: "exact extension", register: []Extractor{goLang}, ext: ".go", want: goLang, wantOK: true},
		{name: "without leading dot", register: []Extractor{goLang}, ext: "go", want: goLang, wantOK: true},
		{name: "uppercase", register: []Extractor{goLang}, ext: "GO", want: goLang, wantOK: true},
		{name: "mixed case", register: []Extractor{goLang}, ext: "Go", want: goLang, wantOK: true},
		{name: "empty string", register: []Extractor{goLang}, ext: "", wantOK: false},
		{name: "dot only", register: []Extractor{goLang}, ext: ".", wantOK: false},
		{name: "unknown extension", register: []Extractor{goLang}, ext: ".rs", wantOK: false},
		{name: "no languages registered", ext: ".go", wantOK: false},
		{name: "extension registered without dot", register: []Extractor{markdown}, ext: ".md", want: markdown, wantOK: true},
		{name: "extension registered without dot, no leading dot", register: []Extractor{markdown}, ext: "md", want: markdown, wantOK: true},
		{name: "extension registered without dot, uppercase", register: []Extractor{markdown}, ext: ".MD", want: markdown, wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetRegistry()
			for _, e := range tt.register {
				Register(e)
			}
			got, ok := For(tt.ext)
			if ok != tt.wantOK {
				t.Fatalf("For(%q) ok = %v, want %v", tt.ext, ok, tt.wantOK)
			}
			if ok && got != tt.want {
				t.Errorf("For(%q) = %q, want %q", tt.ext, got.Name(), tt.want.Name())
			}
		})
	}
}

func TestSelected(t *testing.T) {
	goLang := &fakeExtractor{name: "go", exts: []string{".go"}}
	python := &fakeExtractor{name: "python", exts: []string{".py"}}
	rust := &fakeExtractor{name: "rust", exts: []string{".rs"}}
	all := []Extractor{goLang, python, rust}

	tests := []struct {
		name     string
		register []Extractor
		langs    []string
		want     []Extractor
	}{
		{
			name:     "nil selects all, sorted by name",
			register: all,
			langs:    nil,
			want:     []Extractor{goLang, python, rust},
		},
		{
			name:     "empty slice selects all, sorted by name",
			register: all,
			langs:    []string{},
			want:     []Extractor{goLang, python, rust},
		},
		{
			name:     "empty registry selects nothing",
			register: nil,
			langs:    nil,
			want:     []Extractor{},
		},
		{
			name:     "subset is sorted by name, not input order",
			register: all,
			langs:    []string{"rust", "go"},
			want:     []Extractor{goLang, rust},
		},
		{
			name:     "duplicates are removed",
			register: all,
			langs:    []string{"python", "go", "python", "rust", "go"},
			want:     []Extractor{goLang, python, rust},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetRegistry()
			for _, e := range tt.register {
				Register(e)
			}
			got, err := Selected(tt.langs)
			if err != nil {
				t.Fatalf("Selected(%v) unexpected error: %v", tt.langs, err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("Selected(%v) returned %d extractors, want %d", tt.langs, len(got), len(tt.want))
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("Selected(%v)[%d] = %q, want %q", tt.langs, i, got[i].Name(), tt.want[i].Name())
				}
			}
		})
	}
}

func TestSelectedUnknown(t *testing.T) {
	goLang := &fakeExtractor{name: "go", exts: []string{".go"}}
	python := &fakeExtractor{name: "python", exts: []string{".py"}}
	tests := []struct {
		name     string
		register []Extractor
		langs    []string
		wantErr  string
	}{
		{
			name:     "single available language",
			register: []Extractor{goLang},
			langs:    []string{"rust"},
			wantErr:  `unknown language "rust"; available: go`,
		},
		{
			name:     "available list is sorted",
			register: []Extractor{python, goLang},
			langs:    []string{"rust"},
			wantErr:  `unknown language "rust"; available: go, python`,
		},
		{
			name:     "unknown name after a known one",
			register: []Extractor{goLang},
			langs:    []string{"go", "cobol"},
			wantErr:  `unknown language "cobol"; available: go`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetRegistry()
			for _, e := range tt.register {
				Register(e)
			}
			got, err := Selected(tt.langs)
			if err == nil {
				t.Fatalf("Selected(%v) = %v, want error %q", tt.langs, got, tt.wantErr)
			}
			if err.Error() != tt.wantErr {
				t.Errorf("Selected(%v) error = %q, want %q", tt.langs, err.Error(), tt.wantErr)
			}
			if got != nil {
				t.Errorf("Selected(%v) = %v, want nil on error", tt.langs, got)
			}
		})
	}
}

func TestRegisterPanics(t *testing.T) {
	tests := []struct {
		name      string
		register  func()
		wantPanic bool
		wantSub   string
		wantLangs []string
	}{
		{
			name: "duplicate name",
			register: func() {
				Register(&fakeExtractor{name: "go", exts: []string{".go"}})
				Register(&fakeExtractor{name: "go", exts: []string{".golang"}})
			},
			wantPanic: true,
			wantSub:   "already registered",
			wantLangs: []string{"go"},
		},
		{
			name: "extension owned by another language, normalized match",
			register: func() {
				Register(&fakeExtractor{name: "go", exts: []string{".go"}})
				Register(&fakeExtractor{name: "rust", exts: []string{".GO"}})
			},
			wantPanic: true,
			wantSub:   "already owned",
			wantLangs: []string{"go"},
		},
		{
			name: "same extension listed twice by one language is fine",
			register: func() {
				Register(&fakeExtractor{name: "go", exts: []string{".go", ".go"}})
			},
			wantPanic: false,
			wantLangs: []string{"go"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resetRegistry()
			var recovered any
			func() {
				defer func() { recovered = recover() }()
				tt.register()
			}()
			if tt.wantPanic && recovered == nil {
				t.Fatal("Register did not panic")
			}
			if !tt.wantPanic && recovered != nil {
				t.Fatalf("Register panicked unexpectedly: %v", recovered)
			}
			if tt.wantPanic {
				msg := fmt.Sprint(recovered)
				if !strings.Contains(msg, tt.wantSub) {
					t.Errorf("panic message %q does not mention %q", msg, tt.wantSub)
				}
			}
			if got := Languages(); !reflect.DeepEqual(got, tt.wantLangs) {
				t.Errorf("Languages() after Register = %v, want %v", got, tt.wantLangs)
			}
		})
	}
}
