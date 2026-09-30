package segments

import (
	"errors"
	"testing"
)

func TestQCSeverityFiltersUnresolvedFindings(t *testing.T) {
	r, ctx := regressionRepository(t)
	seedRegression(t, r, ctx, regressionSet())
	for _, f := range []struct {
		id       string
		ordinal  int
		severity string
		resolved int
	}{{"e1", 1, "error", 0}, {"e2", 1, "error", 0}, {"e3", 2, "error", 1}, {"w1", 2, "warning", 0}} {
		_, err := r.db.Write.ExecContext(ctx, `INSERT INTO qc_results(id,project_id,segment_id,stage,severity,code,message,resolved,created_at) VALUES(?,'p',?,'qc',?,'test','test',?,'now')`, f.id, DeriveID("p", f.ordinal), f.severity, f.resolved)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		severity       string
		count, ordinal int
	}{{"error", 1, 1}, {"warning", 1, 2}, {"info", 0, 0}, {"", 2, 0}} {
		rows, total, err := r.List(ctx, "p", ListQuery{QCSeverity: tc.severity})
		if err != nil {
			t.Fatal(err)
		}
		if total != tc.count || len(rows) != tc.count || (tc.ordinal != 0 && rows[0].Ordinal != tc.ordinal) {
			t.Fatalf("severity %q: rows=%+v total=%d", tc.severity, rows, total)
		}
	}
	if _, _, err := r.List(ctx, "p", ListQuery{QCSeverity: "fatal"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("unknown severity accepted: %v", err)
	}
}
