package qdrant_test

import (
	"os"
	"testing"

	"github.com/zarldev/zarl/qdrant"
)

func TestEnsureCollectionAndUpsertSearch(t *testing.T) {
	if testing.Short() {
		t.Skip("requires running Qdrant")
	}

	url := os.Getenv("QDRANT_URL")
	if url == "" {
		url = "http://localhost:6333"
	}

	ctx := t.Context()
	col := "test_integration"
	c := qdrant.NewClient(url)

	// Create collection (and verify idempotency).
	if err := c.EnsureCollection(ctx, col, 4); err != nil {
		t.Fatalf("EnsureCollection: %v", err)
	}
	if err := c.EnsureCollection(ctx, col, 4); err != nil {
		t.Fatalf("EnsureCollection (idempotent): %v", err)
	}

	// Upsert two points (IDs must be UUIDs or unsigned integers).
	idA := "00000000-0000-0000-0000-000000000001"
	idB := "00000000-0000-0000-0000-000000000002"
	points := []qdrant.Point{
		{
			ID:      idA,
			Vector:  []float32{1, 0, 0, 0},
			Payload: map[string]any{"kind": "alpha"},
		},
		{
			ID:      idB,
			Vector:  []float32{0, 1, 0, 0},
			Payload: map[string]any{"kind": "beta"},
		},
	}
	if err := c.Upsert(ctx, col, points); err != nil {
		t.Fatalf("Upsert: %v", err)
	}

	// Search with a vector close to point-a — top result should be point-a.
	results, err := c.Search(ctx, qdrant.SearchRequest{
		Collection: col,
		Vector:     []float32{1, 0, 0, 0},
		Limit:      2,
	})
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(results) == 0 {
		t.Fatal("Search returned no results")
	}
	if results[0].ID != idA {
		t.Errorf("top result: got %q, want %q", results[0].ID, idA)
	}

	// Search with a filter that matches only point-b.
	filter := &qdrant.Filter{
		Must: []qdrant.FieldCondition{
			{Key: "kind", Match: qdrant.MatchValue{Value: "beta"}},
		},
	}
	filtered, err := c.Search(ctx, qdrant.SearchRequest{
		Collection: col,
		Vector:     []float32{0, 1, 0, 0},
		Filter:     filter,
		Limit:      2,
	})
	if err != nil {
		t.Fatalf("Search with filter: %v", err)
	}
	if len(filtered) == 0 {
		t.Fatal("filtered search returned no results")
	}
	if filtered[0].ID != idB {
		t.Errorf("filtered top result: got %q, want %q", filtered[0].ID, idB)
	}

	// Delete point-a by ID.
	if err := c.DeleteByID(ctx, col, idA); err != nil {
		t.Fatalf("DeleteByID: %v", err)
	}
}
