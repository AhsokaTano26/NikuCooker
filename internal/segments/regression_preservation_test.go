package segments

import (
	"context"
	"github.com/AhsokaTano26/NikuCooker/internal/database"
	"github.com/AhsokaTano26/NikuCooker/internal/subtitle"
	"path/filepath"
	"testing"
)

func regressionRepository(t *testing.T) (*Repository, context.Context) {
	t.Helper()
	ctx := context.Background()
	db, err := database.Open(database.Options{Path: filepath.Join(t.TempDir(), "audit.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err = database.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	_, err = db.Write.ExecContext(ctx, `INSERT INTO projects(id,name,source_path,source_language,target_language,style,status,config_json,created_at,updated_at) VALUES('p','p','a','ja','zh','natural','active','{}','now','now')`)
	if err != nil {
		t.Fatal(err)
	}
	return NewRepository(db), ctx
}
func regressionSet() *subtitle.Set {
	text := "你好"
	other := "再见"
	return &subtitle.Set{SourceLanguage: "ja", TargetLanguage: "zh", Segments: []*subtitle.Segment{
		{ID: "s1", Start: 1, End: 3, SourceLanguage: "ja", TargetLanguage: "zh", SourceText: "こんにちは", TranslatedText: &text, Words: []subtitle.WordTimestamp{{Start: 1, End: 2, Text: "こん"}, {Start: 2, End: 3, Text: "にちは"}}},
		{ID: "s2", Start: 4, End: 5, SourceLanguage: "ja", TargetLanguage: "zh", SourceText: "さようなら", TranslatedText: &other},
	}}
}
func seedRegression(t *testing.T, r *Repository, ctx context.Context, set *subtitle.Set) {
	t.Helper()
	if err := r.ReplaceFromArtifacts(ctx, "p", set, Lineage{}); err != nil {
		t.Fatal(err)
	}
}
func TestManualFieldsSurviveRerun(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	seedRegression(t, r, ctx, set)
	start := .5
	end := 3.5
	speaker := "Alice"
	tags := []string{"manual"}
	text := "人工译文"
	if _, err := r.Apply(ctx, "p", DeriveID("p", 1), Edit{Start: &start, End: &end, Speaker: &speaker, Tags: &tags, TranslatedText: &text}); err != nil {
		t.Fatal(err)
	}
	seedRegression(t, r, ctx, set)
	got, err := r.Get(ctx, "p", DeriveID("p", 1))
	if err != nil {
		t.Fatal(err)
	}
	if got.Start != start || got.End != end || got.Speaker == nil || *got.Speaker != speaker || len(got.Tags) != 1 || got.TranslatedText == nil || *got.TranslatedText != text {
		t.Fatalf("manual fields overwritten: %+v", got)
	}
	if got.CPS == nil || *got.CPS != float64(subtitle.RuneCount(text))/(end-start) {
		t.Fatalf("stale CPS: %v", got.CPS)
	}
}
func TestChangedSourceDoesNotInheritHumanTranslation(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	seedRegression(t, r, ctx, set)
	text := "人工译文"
	if _, err := r.Apply(ctx, "p", DeriveID("p", 1), Edit{TranslatedText: &text}); err != nil {
		t.Fatal(err)
	}
	changed := regressionSet()
	changed.Segments[0].SourceText = "別の文"
	changed.Segments[0].Words = nil
	changed.Segments[0].SetTranslation("另一句")
	seedRegression(t, r, ctx, changed)
	got, err := r.Get(ctx, "p", DeriveID("p", 1))
	if err != nil {
		t.Fatal(err)
	}
	if got.TranslatedText == nil || *got.TranslatedText != "另一句" || got.IsEdited {
		t.Fatalf("different source inherited old edit: %+v", got)
	}
}
func TestTargetLanguageChangeInvalidatesHumanTranslation(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	seedRegression(t, r, ctx, set)
	text := "人工译文"
	start := .5
	end := 3.5
	if _, err := r.Apply(ctx, "p", DeriveID("p", 1), Edit{TranslatedText: &text, Start: &start, End: &end}); err != nil {
		t.Fatal(err)
	}
	set.TargetLanguage = "en"
	for _, s := range set.Segments {
		s.TargetLanguage = "en"
		s.SetTranslation("English")
	}
	seedRegression(t, r, ctx, set)
	got, err := r.Get(ctx, "p", DeriveID("p", 1))
	if err != nil {
		t.Fatal(err)
	}
	if got.TargetLanguage != "en" || got.TranslatedText == nil || *got.TranslatedText != "English" || got.Start != start || got.End != end {
		t.Fatalf("language change retained old translation: %+v", got)
	}
}
func TestSplitStructureAndShiftedEditsSurviveRerun(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	seedRegression(t, r, ctx, set)
	text := "人工告别"
	if _, err := r.Apply(ctx, "p", DeriveID("p", 2), Edit{TranslatedText: &text}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Split(ctx, "p", DeriveID("p", 1), 2); err != nil {
		t.Fatal(err)
	}
	seedRegression(t, r, ctx, set)
	lines, total, err := r.List(ctx, "p", ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 || lines[2].SourceText != "さようなら" || lines[2].TranslatedText == nil || *lines[2].TranslatedText != text || lines[0].TranslatedText != nil || lines[1].TranslatedText != nil {
		t.Fatalf("split or shifted edit corrupted: %+v", lines)
	}
}
func TestMergeStructureSurvivesRerun(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	seedRegression(t, r, ctx, set)
	if _, _, err := r.Merge(ctx, "p", DeriveID("p", 1), true); err != nil {
		t.Fatal(err)
	}
	seedRegression(t, r, ctx, set)
	_, total, err := r.List(ctx, "p", ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 {
		t.Fatalf("rerun undid manual merge: %d", total)
	}
}

func TestStructuredTargetChangeClearsOldTranslation(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	seedRegression(t, r, ctx, set)
	if _, _, err := r.Split(ctx, "p", DeriveID("p", 1), 2); err != nil {
		t.Fatal(err)
	}
	set.TargetLanguage = "en"
	for _, s := range set.Segments {
		s.TargetLanguage = "en"
		s.SetTranslation("English")
	}
	seedRegression(t, r, ctx, set)
	lines, total, err := r.List(ctx, "p", ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 {
		t.Fatalf("lost structure: %d", total)
	}
	for _, line := range lines {
		if line.TargetLanguage != "en" || line.TranslatedText != nil || !line.NeedsReview {
			t.Fatalf("old target translation retained: %+v", line)
		}
	}
}

func TestMergeWithPartialWordTimingsPreservesBothSources(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	seedRegression(t, r, ctx, set)
	merged, _, err := r.Merge(ctx, "p", DeriveID("p", 1), true)
	if err != nil {
		t.Fatal(err)
	}
	if merged.SourceText != "こんにちはさようなら" {
		t.Fatalf("untimed source lost during merge: %q", merged.SourceText)
	}
	if len(merged.Words) != 0 {
		t.Fatal("partial word timings incorrectly claim to cover merged source")
	}
}

func TestLegacySplitSurvivesRerun(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	seedRegression(t, r, ctx, set)
	if _, _, err := r.Split(ctx, "p", DeriveID("p", 1), 2); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Write.ExecContext(ctx, `UPDATE segments SET metadata_json = '{}' WHERE project_id = 'p'`); err != nil {
		t.Fatal(err)
	}
	seedRegression(t, r, ctx, set)
	_, total, err := r.List(ctx, "p", ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 3 {
		t.Fatalf("legacy split overwritten: %d", total)
	}
}
func TestLegacyMergeSurvivesRerun(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	seedRegression(t, r, ctx, set)
	if _, _, err := r.Merge(ctx, "p", DeriveID("p", 1), true); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Write.ExecContext(ctx, `UPDATE segments SET metadata_json = '{}' WHERE project_id = 'p'`); err != nil {
		t.Fatal(err)
	}
	seedRegression(t, r, ctx, set)
	_, total, err := r.List(ctx, "p", ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 {
		t.Fatalf("legacy merge overwritten: %d", total)
	}
}

func TestLegacyEditedRowsDoNotBlockChangedASRContent(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	seedRegression(t, r, ctx, set)
	text := "旧人工译文"
	if _, err := r.Apply(ctx, "p", DeriveID("p", 1), Edit{TranslatedText: &text}); err != nil {
		t.Fatal(err)
	}
	changed := regressionSet()
	changed.Segments = changed.Segments[:1]
	changed.Segments[0].SourceText = "新しい原文"
	changed.Segments[0].Words = nil
	changed.Segments[0].SetTranslation("新的识别结果")
	seedRegression(t, r, ctx, changed)
	rows, total, err := r.List(ctx, "p", ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || rows[0].SourceText != "新しい原文" {
		t.Fatalf("ordinary edited row mistaken for legacy splice: %+v", rows)
	}
}

func TestMarkedStructureDoesNotHideChangedASRContent(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	seedRegression(t, r, ctx, set)
	if _, _, err := r.Split(ctx, "p", DeriveID("p", 1), 2); err != nil {
		t.Fatal(err)
	}
	changed := regressionSet()
	changed.Segments[0].SourceText = "新しい認識結果"
	changed.Segments[0].Words = nil
	changed.Segments[0].SetTranslation("新识别结果")
	seedRegression(t, r, ctx, changed)
	rows, total, err := r.List(ctx, "p", ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || rows[0].SourceText != "新しい認識結果" {
		t.Fatalf("old marked structure hid changed ASR: %+v", rows)
	}
}
func TestOrdinaryUntranslatedArtifactsAreNotLegacySplits(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	if _, err := r.db.Write.ExecContext(ctx, `INSERT INTO artifacts(id,project_id,stage,input_hash,config_hash,key,status,path,created_at) VALUES('a','p','translation','i','c','k','ready','a','now')`); err != nil {
		t.Fatal(err)
	}
	set.Segments[0].SourceText = "こん"
	set.Segments[1].SourceText = "にちはさようなら"
	for _, line := range set.Segments {
		line.Words = nil
		line.TranslatedText = nil
		line.NeedsReview = true
		line.Tags = []string{subtitle.TagUntranslated}
	}
	if err := r.ReplaceFromArtifacts(ctx, "p", set, Lineage{TranslationArtifactID: "a"}); err != nil {
		t.Fatal(err)
	}
	current, err := r.CurrentLines(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	if HasManualStructure(current, regressionSet()) {
		t.Error("ordinary untranslated artifacts mistaken for a manual split")
	}
	seedRegression(t, r, ctx, regressionSet())
	rows, _, err := r.List(ctx, "p", ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if rows[0].SourceText != "こんにちは" {
		t.Fatalf("ordinary ASR segmentation change blocked: %+v", rows)
	}
}
