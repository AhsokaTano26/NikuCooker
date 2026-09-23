package app

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestAppUsesMediaToolsBesideItsExecutableWithoutPATH(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	executableDir := filepath.Dir(executable)
	for _, base := range []string{"ffmpeg", "ffprobe"} {
		name := base
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		path := filepath.Join(executableDir, name)
		file, createErr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
		if createErr != nil {
			t.Fatalf("create bundled %s fixture: %v", base, createErr)
		}
		if closeErr := file.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
		t.Cleanup(func() { _ = os.Remove(path) })
	}

	dataDir := t.TempDir()
	application, err := New(context.Background(), Options{
		Flags: map[string]any{
			"storage": map[string]any{
				"data_dir":  dataDir,
				"model_dir": filepath.Join(dataDir, "models"),
			},
		},
		Environ:      []string{},
		CodeRevision: "test-bundled-media",
		Log:          slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatalf("New without PATH: %v", err)
	}
	t.Cleanup(func() { _ = application.Close() })

	if application.Media.Source() != "bundled" {
		t.Fatalf("media source = %q, want bundled", application.Media.Source())
	}
}
