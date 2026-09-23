package api

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/AhsokaTano26/NikuCooker/internal/app"
	"github.com/AhsokaTano26/NikuCooker/internal/media"
)

func TestSystemOverviewReportsResolvedMediaCapabilities(t *testing.T) {
	dataDir := t.TempDir()
	application, err := app.New(context.Background(), app.Options{
		Flags: map[string]any{
			"storage": map[string]any{
				"data_dir":  dataDir,
				"model_dir": filepath.Join(dataDir, "models"),
			},
		},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = application.Close() })

	application.Media = media.NewWithRunner(func(
		_ context.Context,
		_ string,
		args []string,
		stdout, _ io.Writer,
	) error {
		switch {
		case containsArgument(args, "-version"):
			_, _ = io.WriteString(stdout, "ffmpeg version 6.1.1-static\n")
		case containsArgument(args, "-encoders"):
			_, _ = io.WriteString(stdout, " V..... h264_videotoolbox VideoToolbox H.264\n")
		case containsArgument(args, "-filters"):
			_, _ = io.WriteString(stdout, " T.. subtitles V->V Render text subtitles\n")
		}
		return nil
	}, nil)

	server, err := New(Options{App: application, Version: "test", Commit: "test"})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("GET", "/api/v1/system", nil)
	response := httptest.NewRecorder()
	server.getSystem(response, request)
	if response.Code != 200 {
		t.Fatalf("status = %d: %s", response.Code, response.Body.String())
	}

	var overview systemOverview
	if err := json.Unmarshal(response.Body.Bytes(), &overview); err != nil {
		t.Fatal(err)
	}
	if overview.Media.Source != "path" || overview.Media.FFmpeg != "ffmpeg" || overview.Media.FFprobe != "ffprobe" {
		t.Fatalf("media resolution = %+v", overview.Media)
	}
	if overview.Media.Version != "6.1.1-static" {
		t.Fatalf("version = %q", overview.Media.Version)
	}
	if !overview.Media.CanBurnSubtitles {
		t.Fatal("subtitles filter was not reported")
	}
	if overview.Media.VideoEncoder != "h264_videotoolbox" {
		t.Fatalf("encoder = %q", overview.Media.VideoEncoder)
	}
}

func containsArgument(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}
