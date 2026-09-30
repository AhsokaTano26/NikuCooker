package artifact

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestArtifactIDsAreProjectScoped(t *testing.T) {
	first, dir := newTestStore(t)
	ctx := context.Background()
	if _, err := first.db.Write.ExecContext(ctx, `INSERT INTO projects (id,name,source_path,source_language,target_language,created_at,updated_at) VALUES ('proj_2','second','source.mp4','ja','zh-Hans','now','now')`); err != nil {
		t.Fatal(err)
	}
	second := NewStore(first.db, "proj_2", filepath.Join(filepath.Dir(dir), "proj_2"))
	var ids []string
	for _, store := range []*Store{first, second} {
		w, err := store.Begin(baseInputs())
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(w.Dir(), "asr.json"), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
		a, err := w.Commit(ctx, Result{Primary: "asr.json"})
		if err != nil {
			t.Fatalf("second project must accept identical content: %v", err)
		}
		ids = append(ids, a.ID)
		found, err := store.Lookup(ctx, a.Key)
		if err != nil || found == nil || found.ProjectID != store.projectID {
			t.Fatalf("project lookup failed: %v, %v", found, err)
		}
	}
	if ids[0] == ids[1] {
		t.Fatal("different projects share a global artifact ID")
	}
}

func TestBeginPreservesLegacyArtifactIdentity(t *testing.T) {
	store, _ := newTestStore(t)
	key, inputHash, configHash, err := DeriveKey(baseInputs())
	if err != nil {
		t.Fatal(err)
	}
	legacyID := IDForKey(key)
	a := &Artifact{ID: legacyID, ProjectID: store.projectID, Stage: "asr", InputHash: inputHash, ConfigHash: configHash, Key: key, Status: StatusFailed, Path: store.relDir("asr", legacyID)}
	if err := store.insert(context.Background(), a, "{}"); err != nil {
		t.Fatal(err)
	}
	w, err := store.Begin(baseInputs())
	if err != nil {
		t.Fatal(err)
	}
	if w.ID() != legacyID {
		t.Fatalf("legacy ID changed from %s to %s", legacyID, w.ID())
	}
	if err := os.WriteFile(filepath.Join(w.Dir(), "asr.json"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	committed, err := w.Commit(context.Background(), Result{Primary: "asr.json"})
	if err != nil {
		t.Fatal(err)
	}
	if committed.ID != legacyID {
		t.Fatal("legacy artifact references changed")
	}
}
