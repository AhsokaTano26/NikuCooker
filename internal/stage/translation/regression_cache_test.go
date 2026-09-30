package translation

import (
	"context"
	"github.com/AhsokaTano26/NikuCooker/internal/stage"
	"reflect"
	"testing"
)

func TestSemanticInputsInvalidateCache(t *testing.T) {
	a := &stage.Env{Project: stage.ProjectInfo{Style: "literal"}}
	b := &stage.Env{Project: stage.ProjectInfo{Style: "fansub"}}
	x, err := New().Fingerprint(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	y, err := New().Fingerprint(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(x, y) {
		t.Fatal("translation cache ignores project style")
	}
}
