package platform

import (
	"reflect"
	"runtime"
	"testing"
)

func TestPrependPathAddsMissingPATHWithoutMutatingInput(t *testing.T) {
	original := []string{"LANG=zh_CN.UTF-8", "NIKUCOOKER_TEST=1"}
	before := append([]string(nil), original...)

	got := PrependPath(original, "/release")

	if !reflect.DeepEqual(original, before) {
		t.Fatalf("input mutated: got %v, want %v", original, before)
	}
	separator := ":"
	if runtime.GOOS == "windows" {
		separator = ";"
	}
	wantPath := "PATH=/release"
	if len(got) != 3 || got[0] != wantPath {
		t.Fatalf("environment = %v, want %q first plus two preserved entries (separator %q)", got, wantPath, separator)
	}
	if got[1] != original[0] || got[2] != original[1] {
		t.Fatalf("unrelated entries were not preserved: %v", got)
	}
}

func TestPrependPathPlacesResolvedDirectoryBeforeExistingPATH(t *testing.T) {
	got := prependPathForOS([]string{"LANG=C", "PATH=/usr/bin:/bin"}, "/release", "linux")
	want := []string{"PATH=/release:/usr/bin:/bin", "LANG=C"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("environment = %v, want %v", got, want)
	}
}

func TestPrependPathUsesWindowsCaseInsensitiveEnvironmentSemantics(t *testing.T) {
	got := prependPathForOS(
		[]string{"Path=C:\\Windows", "TEMP=C:\\Temp", "PATH=C:\\duplicate"},
		`C:\NikuCooker`,
		"windows",
	)
	want := []string{`PATH=C:\NikuCooker;C:\Windows`, `TEMP=C:\Temp`}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("environment = %v, want %v", got, want)
	}
}

func TestPrependPathWithEmptyDirectoryReturnsAnIndependentCopy(t *testing.T) {
	original := []string{"PATH=/usr/bin", "LANG=C"}
	got := PrependPath(original, "")
	if !reflect.DeepEqual(got, original) {
		t.Fatalf("environment = %v, want unchanged %v", got, original)
	}
	got[0] = "PATH=/changed"
	if original[0] != "PATH=/usr/bin" {
		t.Fatalf("returned slice aliases input: %v", original)
	}
}
