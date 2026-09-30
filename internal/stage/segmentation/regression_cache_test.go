package segmentation

import (
	"context"
	"github.com/AhsokaTano26/NikuCooker/internal/stage"
	"reflect"
	"testing"
)

func TestSemanticInputsInvalidateCache(t *testing.T) {
	a := &stage.Env{Project: stage.ProjectInfo{SourceLanguage: "ja", TargetLanguage: "zh"}}
	b := &stage.Env{Project: stage.ProjectInfo{SourceLanguage: "en", TargetLanguage: "en"}}
	x, err := New().Fingerprint(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	y, err := New().Fingerprint(context.Background(), b)
	if err != nil {
		t.Fatal(err)
	}
	if reflect.DeepEqual(x, y) {
		t.Fatal("segmentation cache ignores project languages")
	}
}
