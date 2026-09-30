package project

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/AhsokaTano26/NikuCooker/internal/database"
	"github.com/AhsokaTano26/NikuCooker/internal/segments"
	"github.com/AhsokaTano26/NikuCooker/internal/subtitle"
)

func TestRecentlyEditedSubtitlesPreventProjectExpiration(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	db, err := database.Open(database.Options{Path: filepath.Join(root, "test.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	s := NewService(db, root)
	p, err := s.Create(ctx, CreateRequest{Name: "edited", SourceLanguage: "ja", TargetLanguage: "zh-Hans", Style: "natural"})
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-40 * 24 * time.Hour).UTC().Format(time.RFC3339Nano)
	if _, err := db.Write.ExecContext(ctx, "UPDATE projects SET created_at=?, updated_at=? WHERE id=?", old, old, p.ID); err != nil {
		t.Fatal(err)
	}
	repo := segments.NewRepository(db)
	set := &subtitle.Set{SourceLanguage: "ja", TargetLanguage: "zh-Hans", Segments: []*subtitle.Segment{{ID: "seg_0001", Start: 1, End: 2, SourceLanguage: "ja", TargetLanguage: "zh-Hans", SourceText: "はい"}}}
	if err := repo.ReplaceFromArtifacts(ctx, p.ID, set, segments.Lineage{}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Write.ExecContext(ctx, "UPDATE segments SET updated_at=? WHERE project_id=?", old, p.ID); err != nil {
		t.Fatal(err)
	}
	idle, err := s.IdleSince(ctx, 30*24*time.Hour)
	if err != nil || len(idle) != 1 {
		t.Fatalf("before edit idle=%v err=%v", idle, err)
	}
	text := "刚修改的译文"
	if _, err := repo.Apply(ctx, p.ID, segments.DeriveID(p.ID, 1), segments.Edit{TranslatedText: &text}); err != nil {
		t.Fatal(err)
	}
	idle, err = s.IdleSince(ctx, 30*24*time.Hour)
	if err != nil || len(idle) != 0 {
		t.Fatalf("just edited project eligible for deletion: idle=%v err=%v", idle, err)
	}
	deleted, err := s.DeleteIfIdle(ctx, p.ID, 30*24*time.Hour)
	if err != nil || deleted {
		t.Fatalf("fresh activity must prevent stale maintenance deletion: deleted=%v err=%v", deleted, err)
	}
	if _, err := s.Get(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Write.ExecContext(ctx, "UPDATE segments SET updated_at=? WHERE project_id=?", old, p.ID); err != nil {
		t.Fatal(err)
	}
	deleted, err = s.DeleteIfIdle(ctx, p.ID, 30*24*time.Hour)
	if err != nil || !deleted {
		t.Fatalf("truly idle project must be deleted: deleted=%v err=%v", deleted, err)
	}
}
