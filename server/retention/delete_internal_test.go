package retention

import (
	"context"
	"fmt"
	"iter"
	"strings"
	"testing"

	"github.com/tim-riep/invocheck/server/blob"
)

// streamCheck records, at each object its List yields, whether the
// objects yielded before it were deleted already.
type streamCheck struct {
	blob.Store
	yielded, deleted int
	behind           int
}

func (s *streamCheck) List(ctx context.Context, prefix string) iter.Seq2[blob.Object, error] {
	return func(yield func(blob.Object, error) bool) {
		for o, err := range s.Store.List(ctx, prefix) {
			if s.deleted < s.yielded {
				s.behind = max(s.behind, s.yielded-s.deleted)
			}
			s.yielded++
			if !yield(o, err) {
				return
			}
		}
	}
}

func (s *streamCheck) Delete(ctx context.Context, key string) error {
	s.deleted++
	return s.Store.Delete(ctx, key)
}

// A tenant's objects are deleted as they are listed, not all keys read
// first (AE3); other tenants' objects stay.
func TestDeleteBelowAsListed(t *testing.T) {
	ctx := context.Background()
	fs, err := blob.NewFS(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const n = 300
	for i := range n {
		if err := fs.Put(ctx, fmt.Sprintf("acme/2026/01/01/j%05d/invoice.xml", i), strings.NewReader("x"), 1); err != nil {
			t.Fatal(err)
		}
	}
	fs.Put(ctx, "acme-x/2026/01/01/j1/invoice.xml", strings.NewReader("x"), 1)
	s := &streamCheck{Store: fs}
	if err := deleteBelow(ctx, s, "acme/"); err != nil {
		t.Fatal(err)
	}
	if s.deleted != n || s.behind > 0 {
		t.Errorf("%d of %d deleted; up to %d listed objects waited for their deletion", s.deleted, n, s.behind)
	}
	for o := range fs.List(ctx, "acme/") {
		t.Fatalf("left: %s", o.Key)
	}
	left := 0
	for range fs.List(ctx, "acme-x/") {
		left++
	}
	if left != 1 {
		t.Errorf("another tenant's objects: %d left, want 1", left)
	}
}
