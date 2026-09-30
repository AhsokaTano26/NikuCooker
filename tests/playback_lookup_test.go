package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/AhsokaTano26/NikuCooker/internal/qc"
	"github.com/AhsokaTano26/NikuCooker/internal/segments"
	"github.com/AhsokaTano26/NikuCooker/internal/subtitle"
)

func TestPlaybackLookupFindsOverlappingSegments(t *testing.T) {
	h := newAPIHarness(t)
	id := h.seedProject("overlapping")
	set := &subtitle.Set{SourceLanguage: "ja", TargetLanguage: "zh-Hans"}
	for _, interval := range [][2]float64{{0, 1000}, {1, 2}, {900, 901}} {
		set.Segments = append(set.Segments, &subtitle.Segment{Start: interval[0], End: interval[1], SourceLanguage: "ja", TargetLanguage: "zh-Hans", SourceText: "はい"})
	}
	if err := h.app.Segments.ReplaceFromArtifacts(context.Background(), id, set, segments.Lineage{}); err != nil {
		t.Fatal(err)
	}
	status, body, raw := h.request("GET", "/api/v1/projects/"+id+"/segments?at_time=900.5&order=start", nil)
	if status != http.StatusOK {
		t.Fatalf("status=%d: %s", status, raw)
	}
	if total, _ := body["total"].(float64); total != 2 {
		t.Fatalf("active lookup ignored overlapping interval: %s", raw)
	}
	for _, value := range []string{"-1", "NaN", "Inf", "garbage"} {
		status, _, raw = h.request("GET", "/api/v1/projects/"+id+"/segments?at_time="+value, nil)
		if status != http.StatusBadRequest {
			t.Errorf("invalid time %q accepted: status=%d %s", value, status, raw)
		}
	}
}

func TestSubtitleSeverityFilterUsesOpenFindings(t *testing.T) {
	h := newAPIHarness(t)
	id := h.seedProject("severity")
	ctx := context.Background()
	set := &subtitle.Set{SourceLanguage: "ja", TargetLanguage: "zh-Hans", Segments: []*subtitle.Segment{
		{ID: "first", Start: 0, End: 1, SourceText: "一", SourceLanguage: "ja", TargetLanguage: "zh-Hans"},
		{ID: "second", Start: 1, End: 2, SourceText: "二", SourceLanguage: "ja", TargetLanguage: "zh-Hans"},
	}}
	if err := h.app.Segments.ReplaceFromArtifacts(ctx, id, set, segments.Lineage{}); err != nil {
		t.Fatal(err)
	}
	if err := h.app.Segments.SaveFindings(ctx, id, "qc", []qc.Finding{
		{SegmentID: "first", Stage: "qc", Severity: qc.SeverityError, Code: "ERROR", Message: "error"},
		{SegmentID: "second", Stage: "qc", Severity: qc.SeverityWarning, Code: "WARN", Message: "warning"},
	}, segments.OrdinalMap(id, set)); err != nil {
		t.Fatal(err)
	}
	status, body, raw := h.request("GET", "/api/v1/projects/"+id+"/segments?qc_severity=error", nil)
	if status != http.StatusOK || body["total"] != float64(1) {
		t.Fatalf("severity filter ignored: status=%d body=%s", status, raw)
	}
	if _, err := h.app.DB().Write.ExecContext(ctx, `UPDATE qc_results SET resolved=1 WHERE project_id=? AND severity='error'`, id); err != nil {
		t.Fatal(err)
	}
	status, body, raw = h.request("GET", "/api/v1/projects/"+id+"/segments?qc_severity=error", nil)
	if status != http.StatusOK || body["total"] != float64(0) {
		t.Fatalf("resolved finding still filtered: %s", raw)
	}
	status, _, raw = h.request("GET", "/api/v1/projects/"+id+"/segments?qc_severity=unknown", nil)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid severity accepted: %s", raw)
	}
}
