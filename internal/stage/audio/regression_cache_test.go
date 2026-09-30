package audio

import (
	"github.com/AhsokaTano26/NikuCooker/internal/config"
	"reflect"
	"testing"
)

func TestSemanticInputsInvalidateCache(t *testing.T) {
	a := config.Default()
	b := config.Default()
	b.ASR.Language = "en"
	if reflect.DeepEqual(New().ConfigSubtree(a), New().ConfigSubtree(b)) {
		t.Fatal("audio cache ignores ASR language")
	}
}
