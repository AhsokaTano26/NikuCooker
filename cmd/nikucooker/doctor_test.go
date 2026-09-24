package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/AhsokaTano26/NikuCooker/internal/media"
)

func TestDoctorIdentifiesTheBundledFFmpegSource(t *testing.T) {
	label := mediaSourceLabel("bundled")
	if !strings.Contains(label, "bundled with NikuCooker") {
		t.Fatalf("label = %q", label)
	}
}

func TestDoctorPrioritisesRestoringADamagedReleaseArchive(t *testing.T) {
	fix := applicationStartupFix(errors.Join(errors.New("startup failed"), media.ErrToolNotFound))
	restoreAt := strings.Index(fix, "release archive")
	installAt := strings.Index(fix, "install FFmpeg")
	if restoreAt < 0 || installAt < 0 || restoreAt > installAt {
		t.Fatalf("fix does not put archive restoration before system installation: %q", fix)
	}
}

func TestDoctorDoesNotRecommendReinstallForApplicationControl(t *testing.T) {
	result := runtimeExecutionFailure(`D:\niku\runtime\venv\Scripts\python.exe`,
		errors.New("An Application Control policy has blocked this file."), "")
	if result.Status != "fail" || !strings.Contains(result.Fix, "CodeIntegrity") {
		t.Fatalf("diagnosis = %+v", result)
	}
	if strings.Contains(strings.ToLower(result.Fix), "install it again") {
		t.Fatalf("policy block was treated as a damaged environment: %+v", result)
	}
}
