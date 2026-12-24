package protoextractor

import (
	"strings"
	"testing"
)

func TestParseFileUser(t *testing.T) {
	src := []byte(`
syntax = "proto3";
package acme.v1;
import "a.proto";
import public "b.proto";
option go_package = "x;y";
message Outer {
  string id = 1;
  repeated int32 nums = 2;
  map<string, int64> scores = 3;
  address.Address home = 4;
  oneof choice {
    string phone = 5;
    string fax = 6;
  }
  message Inner {
    bool flag = 1;
  }
  Inner inner = 7;
  reserved 10 to 12;
  option (x) = { a: 1; b: [1, 2] };
}
enum Color {
  COLOR_RED = 0;
  COLOR_BLUE = 1;
}
service Svc {
  rpc Get(Outer) returns (Outer);
  rpc Watch(stream Outer) returns (stream Outer) {
    option deprecated = true;
  }
}
`)
	m, err := parseFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if m.Syntax != "proto3" {
		t.Fatalf("Syntax = %q", m.Syntax)
	}
	if len(m.Imports) != 2 || m.Imports[0] != "a.proto" || m.Imports[1] != "b.proto" {
		t.Fatalf("Imports = %v", m.Imports)
	}
	if len(m.Decls) != 6 {
		t.Fatalf("Decls = %d: %+v", len(m.Decls), m.Decls)
	}
	outer := m.Decls[0]
	if outer.Signature != "message Outer" {
		t.Fatalf("Outer signature = %q", outer.Signature)
	}
	wantMembers := []string{"id: string", "repeated nums: int32", "scores: map<string, int64>", "home: address.Address", "choice.phone: string", "choice.fax: string", "inner: Inner"}
	if strings.Join(outer.Members, "|") != strings.Join(wantMembers, "|") {
		t.Fatalf("Outer members = %v, want %v", outer.Members, wantMembers)
	}
	inner := m.Decls[1]
	if inner.Path != "Outer.Inner" || inner.Signature != "message Outer.Inner" {
		t.Fatalf("Inner = %+v", inner)
	}
	if m.Decls[2].Kind != declEnum || strings.Join(m.Decls[2].Members, ",") != "COLOR_RED,COLOR_BLUE" {
		t.Fatalf("enum = %+v", m.Decls[2])
	}
	if m.Decls[5].Signature != "rpc Watch(stream Outer) returns (stream Outer)" {
		t.Fatalf("Watch signature = %q", m.Decls[5].Signature)
	}
	if m.Decls[4].Signature != "rpc Get(Outer) returns (Outer)" {
		t.Fatalf("Get signature = %q", m.Decls[3].Signature)
	}
}

func TestParseFileProto2(t *testing.T) {
	src := []byte(`syntax = "proto2";
message M {
  required string id = 1;
  optional int32 n = 2 [default = 3];
  repeated .pkg.Other o = 3;
  extensions 100 to max;
  extend Other { optional string x = 100; }
  reserved 5;
}
`)
	m, err := parseFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Decls) != 1 {
		t.Fatalf("Decls = %d", len(m.Decls))
	}
	want := []string{"id: string", "n: int32", "repeated o: pkg.Other"}
	if strings.Join(m.Decls[0].Members, "|") != strings.Join(want, "|") {
		t.Fatalf("members = %v want %v", m.Decls[0].Members, want)
	}
}

func TestParseFileErrors(t *testing.T) {
	for _, tc := range []struct {
		name, src string
	}{
		{"unbalanced", "message M {\n string id = 1;\n"},
		{"unterminated string", "import \"x.proto;\n"},
		{"unterminated comment", "/* never closed\nmessage M {}\n"},
		{"missing semicolon field", "message M { string id = 1 }\n"},
		{"missing semicolon option", "option foo = 1\nmessage M {}\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseFile([]byte(tc.src)); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestLeadingCommentStart(t *testing.T) {
	src := []byte("// one\n// two\nmessage M {}\n")
	if got := leadingCommentStart(src, strings.Index(string(src), "message")); got != 0 {
		t.Fatalf("got %d want 0", got)
	}
	src = []byte("// detached\n\nmessage M {}\n")
	if got := leadingCommentStart(src, strings.Index(string(src), "message")); got != strings.Index(string(src), "message") {
		t.Fatalf("detached: got %d", got)
	}
	src = []byte("/* block\n   comment */\nmessage M {}\n")
	if got := leadingCommentStart(src, strings.Index(string(src), "message")); got != 0 {
		t.Fatalf("block: got %d want 0", got)
	}
}
