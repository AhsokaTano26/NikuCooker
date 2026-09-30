package segments

import (
	"testing"

	"github.com/AhsokaTano26/NikuCooker/internal/subtitle"
)

func TestEnglishWordBoundaryChangesInvalidateManualStructure(t *testing.T) {
	r, ctx := regressionRepository(t)
	old := &subtitle.Set{SourceLanguage: "en", TargetLanguage: "zh", Segments: []*subtitle.Segment{
		{ID: "s1", Start: 0, End: 1, SourceLanguage: "en", TargetLanguage: "zh", SourceText: "therapist"},
		{ID: "s2", Start: 1, End: 2, SourceLanguage: "en", TargetLanguage: "zh", SourceText: "arrives"},
	}}
	seedRegression(t, r, ctx, old)
	if _, _, err := r.Merge(ctx, "p", DeriveID("p", 1), true); err != nil {
		t.Fatal(err)
	}
	changed := &subtitle.Set{SourceLanguage: "en", TargetLanguage: "zh", Segments: []*subtitle.Segment{
		{ID: "s1", Start: 0, End: 2, SourceLanguage: "en", TargetLanguage: "zh", SourceText: "the rapist arrives"},
	}}
	current, err := r.CurrentLines(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	if HasManualStructure(current, changed) {
		t.Error("therapist and the rapist incorrectly considered the same source")
	}
	seedRegression(t, r, ctx, changed)
	current, err = r.CurrentLines(ctx, "p")
	if err != nil {
		t.Fatal(err)
	}
	if current.Segments[0].SourceText != "the rapist arrives" {
		t.Fatalf("new English word boundaries hidden: %q", current.Segments[0].SourceText)
	}
}
func TestSourceContentPreservesNormalEnglishSplitAndMerge(t *testing.T) {
	cases := []struct {
		whole string
		parts []string
	}{{"Hello world", []string{"Hello", "world"}}, {"Hello   world", []string{"Hello", "world"}}, {"今日は晴れ", []string{"今日は", "晴れ"}}}
	for _, tc := range cases {
		whole := []*subtitle.Segment{{SourceText: tc.whole}}
		split := []*subtitle.Segment{}
		for _, part := range tc.parts {
			split = append(split, &subtitle.Segment{SourceText: part})
		}
		if sourceContent(whole) != sourceContent(split) {
			t.Fatalf("ordinary split changed source identity: %q != %q", sourceContent(whole), sourceContent(split))
		}
	}
}
