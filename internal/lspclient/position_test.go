package lspclient

import "testing"

func TestUTF16ColumnASCII(t *testing.T) {
	line := []byte("data, err := h.store.Get(ctx, id)")
	if got := UTF16Column(line, 0); got != 0 {
		t.Fatalf("offset 0: got %d", got)
	}
	off := len("data, err := h.store.")
	if got, want := UTF16Column(line, off), off; got != want {
		t.Fatalf("ASCII offset %d: got %d, want %d", off, got, want)
	}
}

// TestUTF16ColumnCyrillicPrefix is the case the task calls out: a Cyrillic
// comment before the symbol. Every Cyrillic rune is two bytes but one UTF-16
// code unit, so the column must count units, not bytes.
func TestUTF16ColumnCyrillicPrefix(t *testing.T) {
	prefix := "// комментарий "
	line := []byte(prefix + "Store")
	if got, want := UTF16Column(line, len(prefix)), len([]rune(prefix)); got != want {
		t.Fatalf("UTF16Column(%q, %d) = %d, want %d (rune count, not %d bytes)",
			line, len(prefix), got, want, len(prefix))
	}
	if got := UTF16Column(line, len(prefix)); got == len(prefix) {
		t.Fatal("column equals the byte offset: the helper is counting bytes")
	}
}

func TestUTF16ColumnSurrogatePairs(t *testing.T) {
	line := []byte("🚀Store")
	// The emoji is 4 bytes but two UTF-16 code units.
	if got, want := UTF16Column(line, 4), 2; got != want {
		t.Fatalf("after emoji: got %d, want %d", got, want)
	}
	if got, want := UTF16Column(line, 5), 3; got != want {
		t.Fatalf("after emoji+one rune: got %d, want %d", got, want)
	}
}

func TestUTF16ColumnClamps(t *testing.T) {
	line := []byte("abc")
	if got := UTF16Column(line, -5); got != 0 {
		t.Fatalf("negative offset: got %d", got)
	}
	if got, want := UTF16Column(line, 99), 3; got != want {
		t.Fatalf("past end: got %d, want %d", got, want)
	}
}

func TestFileURIRoundTrip(t *testing.T) {
	for _, path := range []string{"/a/b/c.go", "/a b/в.go", "/таб/файл.go"} {
		uri := fileURI(path)
		got, err := uriPath(uri)
		if err != nil {
			t.Fatalf("uriPath(%q): %v", uri, err)
		}
		if got != path {
			t.Fatalf("round trip %q -> %q -> %q", path, uri, got)
		}
	}
}

func TestURIPathRejectsForeignScheme(t *testing.T) {
	if _, err := uriPath("https://example.com/x.go"); err == nil {
		t.Fatal("want error for non-file scheme")
	}
}

// TestUTF16ColumnInvalidBytes checks that invalid UTF-8 bytes each count as
// one unit without desynchronizing from the caller's byte offset.
func TestUTF16ColumnInvalidBytes(t *testing.T) {
	// "a" + invalid byte + "b" + emoji (2 units) + "c"
	line := []byte("a\xffb\U0001F600c")
	for _, tc := range []struct {
		offset, want int
	}{
		{0, 0},
		{1, 1}, // past "a", before the invalid byte
		{2, 2}, // invalid byte counted as one unit
		{3, 3},
		{7, 5}, // through the emoji surrogate pair
		{8, 6}, // whole line
	} {
		if got := UTF16Column(line, tc.offset); got != tc.want {
			t.Fatalf("offset %d: got %d, want %d", tc.offset, got, tc.want)
		}
	}
}
