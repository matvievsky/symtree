package store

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
