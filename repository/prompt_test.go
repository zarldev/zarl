package repository_test

import (
	"context"
	"os"
	"testing"

	"github.com/zarldev/zarl/repository"
	"github.com/zarldev/zarl/repository/gen"
)

func testDB(t *testing.T) *gen.Queries {
	t.Helper()
	dsn := os.Getenv("DOLT_DSN")
	if dsn == "" {
		dsn = "root:@tcp(localhost:3307)/zarl?parseTime=true"
	}
	db, err := repository.NewDB(dsn)
	if err != nil {
		t.Skipf("dolt not available: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return gen.New(db)
}

func TestPromptRepoCreateAndGetActive(t *testing.T) {
	q := testDB(t)
	ctx := context.Background()
	repo := repository.NewPromptRepo(q)

	var prevActiveID repository.PromptID
	if prev, err := repo.GetActive(ctx); err == nil {
		prevActiveID = prev.ID
	}

	p, err := repo.Create(ctx, "test-prompt", "You are a test bot.")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		if prevActiveID != "" {
			repo.SetActive(ctx, prevActiveID)
		}
		repo.Delete(ctx, p.ID)
	})

	if err := repo.SetActive(ctx, p.ID); err != nil {
		t.Fatalf("set active: %v", err)
	}

	active, err := repo.GetActive(ctx)
	if err != nil {
		t.Fatalf("get active after switch: %v", err)
	}
	if active.ID != p.ID {
		t.Errorf("active id = %q, want %q", active.ID, p.ID)
	}
	if !active.Active {
		t.Error("expected active = true")
	}
}

func TestPromptRepoUpdateContent(t *testing.T) {
	q := testDB(t)
	ctx := context.Background()
	repo := repository.NewPromptRepo(q)

	p, err := repo.Create(ctx, "update-test", "original content")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() { repo.Delete(ctx, p.ID) })

	if err := repo.UpdateContent(ctx, p.ID, "updated content"); err != nil {
		t.Fatalf("update: %v", err)
	}

	all, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for _, pr := range all {
		if pr.ID == p.ID && pr.Content != "updated content" {
			t.Errorf("content = %q, want updated content", pr.Content)
		}
	}
}
