package segments

import (
	"errors"
	"math"
	"testing"
)

func TestListAtTimeIncludesOverlapsAndUsesExclusiveEnd(t *testing.T) {
	r, ctx := regressionRepository(t)
	set := regressionSet()
	set.Segments[0].Start = 0
	set.Segments[0].End = 10
	set.Segments[0].Words = nil
	set.Segments[1].Start = 2
	set.Segments[1].End = 3
	seedRegression(t, r, ctx, set)
	for _, tc := range []struct {
		at    float64
		count int
	}{{0, 1}, {2, 2}, {3, 1}, {9, 1}, {10, 0}} {
		rows, total, err := r.List(ctx, "p", ListQuery{AtTime: &tc.at})
		if err != nil {
			t.Fatal(err)
		}
		if total != tc.count || len(rows) != tc.count {
			t.Fatalf("at %v got %d records/%d total", tc.at, len(rows), total)
		}
	}
	for _, at := range []float64{-1, math.NaN(), math.Inf(1)} {
		if _, _, err := r.List(ctx, "p", ListQuery{AtTime: &at}); !errors.Is(err, ErrInvalid) {
			t.Fatalf("accepted invalid time %v: %v", at, err)
		}
	}
}
