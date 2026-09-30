package tests

import (
	"context"
	"github.com/AhsokaTano26/NikuCooker/internal/pipeline"
	"github.com/AhsokaTano26/NikuCooker/internal/segments"
	"github.com/AhsokaTano26/NikuCooker/internal/subtitle"
	"testing"
)

func TestStructuredEditorLinesAreTranslatedOnPipelineRerun(t *testing.T) {
	for _, kind := range []string{"split", "legacy_split", "legacy_merge"} {
		t.Run(kind, func(t *testing.T) { runStructuredEditorRegression(t, kind) })
	}
}
func runStructuredEditorRegression(t *testing.T, kind string) {
	h := newPhase5Harness(t)
	ctx := context.Background()
	repo := segments.NewRepository(h.db)
	initial := h.run(false)
	if err := repo.ReplaceFromArtifacts(ctx, h.projectID, initial, segments.Lineage{}); err != nil {
		t.Fatal(err)
	}
	first := initial.Segments[0]
	if len(first.Words) < 2 {
		t.Fatal("fixture must be splittable")
	}
	expected := len(initial.Segments) + 1
	if kind == "legacy_merge" {
		if _, _, err := repo.Merge(ctx, h.projectID, segments.DeriveID(h.projectID, 1), true); err != nil {
			t.Fatal(err)
		}
		expected = len(initial.Segments) - 1
	} else {
		if _, _, err := repo.Split(ctx, h.projectID, segments.DeriveID(h.projectID, 1), first.Words[1].Start); err != nil {
			t.Fatal(err)
		}
	}
	if kind != "split" {
		if _, err := h.db.Write.ExecContext(ctx, `UPDATE segments SET metadata_json = '{}' WHERE project_id = ?`, h.projectID); err != nil {
			t.Fatal(err)
		}
	}
	for _, target := range []string{"zh-Hans", "en"} {
		opts := h.options(false)
		opts.Services.Lines = repo
		opts.Project.TargetLanguage = target
		plan, err := pipeline.Build(ctx, opts)
		if err != nil {
			t.Fatal(err)
		}
		if err = pipeline.Run(ctx, plan, opts, pipeline.NopObserver{}); err != nil {
			t.Fatal(err)
		}
		var result subtitle.Set
		for _, sp := range plan.Stages {
			if sp.Stage.Spec().Name == "translation" {
				if sp.Artifact == nil {
					t.Fatalf("no translation artifact: %v", sp.Err)
				}
				if err = h.store.Decode(sp.Artifact, &result); err != nil {
					t.Fatal(err)
				}
			}
		}
		if len(result.Segments) != expected {
			t.Fatalf("pipeline ignored split structure: got %d lines", len(result.Segments))
		}
		if err = repo.ReplaceFromArtifacts(ctx, h.projectID, &result, segments.Lineage{}); err != nil {
			t.Fatal(err)
		}
		current, err := repo.CurrentLines(ctx, h.projectID)
		if err != nil {
			t.Fatal(err)
		}
		if len(current.Segments) != expected {
			t.Fatal("persist undid editor split")
		}
		for _, line := range current.Segments {
			if line.TargetLanguage != target || line.TranslatedText == nil || *line.TranslatedText == "" {
				t.Fatalf("structured line not translated for %s: %+v", target, line)
			}
		}
	}
}

func TestMarkedEditorStructureDoesNotHideNewASRInPipeline(t *testing.T) {
	h := newPhase5Harness(t)
	ctx := context.Background()
	repo := segments.NewRepository(h.db)
	initial := h.run(false)
	if err := repo.ReplaceFromArtifacts(ctx, h.projectID, initial, segments.Lineage{}); err != nil {
		t.Fatal(err)
	}
	first := initial.Segments[0]
	if _, _, err := repo.Split(ctx, h.projectID, segments.DeriveID(h.projectID, 1), first.Words[1].Start); err != nil {
		t.Fatal(err)
	}
	h.transcript.retime(0, "これは新しい認識です。")
	opts := h.options(true)
	opts.Services.Lines = repo
	plan, err := pipeline.Build(ctx, opts)
	if err != nil {
		t.Fatal(err)
	}
	if err = pipeline.Run(ctx, plan, opts, pipeline.NopObserver{}); err != nil {
		t.Fatal(err)
	}
	var result subtitle.Set
	for _, sp := range plan.Stages {
		if sp.Stage.Spec().Name == "translation" {
			if sp.Artifact == nil {
				t.Fatalf("no artifact: %v", sp.Err)
			}
			if err = h.store.Decode(sp.Artifact, &result); err != nil {
				t.Fatal(err)
			}
		}
	}
	found := false
	for _, line := range result.Segments {
		if line.SourceText == "これは新しい認識です。" {
			found = true
		}
	}
	if !found {
		t.Fatalf("new ASR hidden by editor structure: %+v", result.Segments)
	}
	if err = repo.ReplaceFromArtifacts(ctx, h.projectID, &result, segments.Lineage{}); err != nil {
		t.Fatal(err)
	}
	current, err := repo.CurrentLines(ctx, h.projectID)
	if err != nil {
		t.Fatal(err)
	}
	if current.Segments[0].SourceText != "これは新しい認識です。" {
		t.Fatalf("new ASR hidden on persistence: %+v", current.Segments)
	}
}
