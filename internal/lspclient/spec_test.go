package lspclient

import (
	"reflect"
	"testing"
)

func TestSpec(t *testing.T) {
	for _, name := range []string{"go", "java", "js", "kotlin", "python", "ts"} {
		spec, ok := Spec(name)
		if !ok {
			t.Errorf("Spec(%q): not found", name)
			continue
		}
		if spec.Name != name {
			t.Errorf("Spec(%q).Name = %q", name, spec.Name)
		}
		if len(spec.Binaries) == 0 {
			t.Errorf("Spec(%q): no binaries", name)
		}
		if len(spec.Extensions) == 0 {
			t.Errorf("Spec(%q): no extensions", name)
		}
		if len(spec.RootMarkers) == 0 {
			t.Errorf("Spec(%q): no root markers", name)
		}
	}
	if _, ok := Spec("rust"); ok {
		t.Errorf("Spec(%q): unknown language accepted", "rust")
	}
}

func TestSpecForExt(t *testing.T) {
	cases := []struct {
		ext  string
		want string
	}{
		{".go", "go"},
		{".kt", "kotlin"},
		{".java", "java"},
		{".ts", "ts"},
		{".tsx", "ts"},
		{".js", "js"},
		{".py", "python"},
	}
	for _, c := range cases {
		spec, ok := SpecForExt(c.ext)
		if !ok {
			t.Errorf("SpecForExt(%q): not found", c.ext)
			continue
		}
		if spec.Name != c.want {
			t.Errorf("SpecForExt(%q).Name = %q, want %q", c.ext, spec.Name, c.want)
		}
	}
	// Normalization: uppercase extensions resolve too.
	if spec, ok := SpecForExt(".GO"); !ok || spec.Name != "go" {
		t.Errorf("SpecForExt(%q) = %+v, %v; want go spec", ".GO", spec, ok)
	}
	if _, ok := SpecForExt(".rs"); ok {
		t.Errorf("SpecForExt(%q): unknown extension accepted", ".rs")
	}
}

func TestGoSpecExact(t *testing.T) {
	spec, ok := Spec("go")
	if !ok {
		t.Fatal("Spec(\"go\"): not found")
	}
	if want := []string{"gopls"}; !reflect.DeepEqual(spec.Binaries, want) {
		t.Errorf("Binaries = %v, want %v", spec.Binaries, want)
	}
	if want := []string{"serve"}; !reflect.DeepEqual(spec.ServeArgs, want) {
		t.Errorf("ServeArgs = %v, want %v", spec.ServeArgs, want)
	}
	if want := []string{"-remote=auto"}; !reflect.DeepEqual(spec.DaemonArgs, want) {
		t.Errorf("DaemonArgs = %v, want %v", spec.DaemonArgs, want)
	}
	if want := []string{".go"}; !reflect.DeepEqual(spec.Extensions, want) {
		t.Errorf("Extensions = %v, want %v", spec.Extensions, want)
	}
	if want := []string{"go.mod"}; !reflect.DeepEqual(spec.RootMarkers, want) {
		t.Errorf("RootMarkers = %v, want %v", spec.RootMarkers, want)
	}
}

func TestSpecNames(t *testing.T) {
	names := SpecNames()
	want := []string{"go", "java", "js", "kotlin", "python", "ts"}
	if !reflect.DeepEqual(names, want) {
		t.Errorf("SpecNames() = %v, want %v", names, want)
	}
	if len(names) != 6 {
		t.Errorf("len(SpecNames()) = %d, want 6", len(names))
	}
}
