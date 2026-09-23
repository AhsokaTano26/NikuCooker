package tests

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

type releaseConfig struct {
	Before struct {
		Hooks []string `yaml:"hooks"`
	} `yaml:"before"`
	Changelog struct {
		Groups []struct {
			Title  string `yaml:"title"`
			Regexp string `yaml:"regexp"`
		} `yaml:"groups"`
	} `yaml:"changelog"`
	Release struct {
		Draft  *bool  `yaml:"draft"`
		Header string `yaml:"header"`
		Footer string `yaml:"footer"`
	} `yaml:"release"`
}

type releaseWorkflow struct {
	Jobs struct {
		Release struct {
			Needs any `yaml:"needs"`
			Steps []struct {
				Name string `yaml:"name"`
				Run  string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"release"`
		Package struct {
			Needs any `yaml:"needs"`
		} `yaml:"package"`
		VerifyFFmpeg struct {
			Strategy struct {
				Matrix struct {
					Include []struct {
						Runner string `yaml:"runner"`
						Target string `yaml:"target"`
					} `yaml:"include"`
				} `yaml:"matrix"`
			} `yaml:"strategy"`
		} `yaml:"verify-ffmpeg"`
	} `yaml:"jobs"`
}

func TestReleaseArchivesBundleVerifiedFFmpegForEveryTarget(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", ".goreleaser.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var cfg releaseConfig
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse .goreleaser.yaml: %v", err)
	}

	if !containsString(cfg.Before.Hooks, "./scripts/fetch-ffmpeg.sh") {
		t.Fatal("GoReleaser does not stage pinned FFmpeg assets before packaging")
	}

	text := string(raw)
	for _, required := range []string{
		"build/ffmpeg/{{ .Os }}_{{ .Arch }}/ffmpeg",
		"build/ffmpeg/{{ .Os }}_{{ .Arch }}/ffprobe",
		"build/ffmpeg/{{ .Os }}_{{ .Arch }}/LICENSE",
		"build/ffmpeg/{{ .Os }}_{{ .Arch }}/README",
		"third_party/ffmpeg",
	} {
		if !strings.Contains(text, required) {
			t.Errorf("release archive mapping is missing %q", required)
		}
	}
	if !strings.Contains(strings.ToLower(cfg.Release.Footer), "ffmpeg and ffprobe are included") {
		t.Error("release notes still require users to install FFmpeg")
	}

	notice, err := os.ReadFile(filepath.Join("..", "third_party", "ffmpeg", "README"))
	if err != nil {
		t.Fatalf("read FFmpeg distribution notice: %v", err)
	}
	for _, required := range []string{
		"7.0.2",
		"9.0.2",
		"GPL-3.0-or-later",
		"John Van Sickle",
		"Martin Riedl",
		"Gyan Doshi",
		"source",
	} {
		if !strings.Contains(string(notice), required) {
			t.Errorf("FFmpeg distribution notice is missing %q", required)
		}
	}
	license, err := os.ReadFile(filepath.Join("..", "third_party", "ffmpeg", "GPL-3.0.txt"))
	if err != nil {
		t.Fatalf("read bundled FFmpeg license: %v", err)
	}
	if !strings.Contains(string(license), "GNU GENERAL PUBLIC LICENSE") {
		t.Error("bundled FFmpeg license is not GPL text")
	}

	for _, doc := range []struct {
		path       string
		required   string
		prohibited string
	}{
		{"README.md", "included in release archives", "only prerequisite is **FFmpeg**"},
		{"README.zh-CN.md", "发布压缩包已经包含", "唯一的前提是 **FFmpeg**"},
		{"INSTALL.md", "included in every release archive", "FFmpeg is still not bundled"},
		{"INSTALL.zh-CN.md", "已经包含 FFmpeg", "FFmpeg 仍然没有打包"},
	} {
		content, readErr := os.ReadFile(filepath.Join("..", doc.path))
		if readErr != nil {
			t.Fatal(readErr)
		}
		if !strings.Contains(string(content), doc.required) {
			t.Errorf("%s does not say %q", doc.path, doc.required)
		}
		if strings.Contains(string(content), doc.prohibited) {
			t.Errorf("%s still says %q", doc.path, doc.prohibited)
		}
	}

	verifyRaw, err := os.ReadFile(filepath.Join("..", "scripts", "verify-archive.sh"))
	if err != nil {
		t.Fatal(err)
	}
	verify := string(verifyRaw)
	for _, required := range []string{
		"no ffmpeg",
		"no ffprobe",
		"third_party/ffmpeg/LICENSE",
		"third_party/ffmpeg/README",
		"is empty",
		"is not executable",
	} {
		if !strings.Contains(verify, required) {
			t.Errorf("archive verifier does not pin failure %q", required)
		}
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func TestTaggedReleasePublishesAfterArchiveVerificationWithReadableNotes(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", ".goreleaser.yaml"))
	if err != nil {
		t.Fatal(err)
	}

	var cfg releaseConfig
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse .goreleaser.yaml: %v", err)
	}

	if cfg.Release.Draft == nil || !*cfg.Release.Draft {
		t.Error("artifacts must stay in a draft until the archive verification passes")
	}
	if strings.TrimSpace(cfg.Release.Header) == "" {
		t.Error("release notes need a user-facing introduction before the commit list")
	}

	for _, message := range []string{
		"feat(web): add subtitle review",
		"fix(render): keep soft subtitles",
	} {
		if title := matchingReleaseGroup(t, cfg.Changelog.Groups, message); title == "" {
			t.Errorf("commit %q is not placed in a readable release-note group", message)
		}
	}

	workflowRaw, err := os.ReadFile(filepath.Join("..", ".github", "workflows", "release.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var workflow releaseWorkflow
	if err := yaml.Unmarshal(workflowRaw, &workflow); err != nil {
		t.Fatalf("parse release workflow: %v", err)
	}

	verifiedAt := workflowStepIndex(workflow.Jobs.Release.Steps, "Check what the archives contain")
	publishedAt := workflowStepIndex(workflow.Jobs.Release.Steps, "Publish verified release")
	if verifiedAt < 0 {
		t.Fatal("release workflow does not verify archive contents")
	}
	if publishedAt <= verifiedAt {
		t.Fatal("release workflow must publish only after archive verification")
	}
	publishCommand := workflow.Jobs.Release.Steps[publishedAt].Run
	for _, required := range []string{"gh release edit", "--draft=false", "--latest"} {
		if !strings.Contains(publishCommand, required) {
			t.Errorf("publish step is missing %q", required)
		}
	}

	wantTargets := map[string]string{
		"ubuntu-24.04":     "linux/amd64",
		"ubuntu-24.04-arm": "linux/arm64",
		"macos-15-intel":   "darwin/amd64",
		"macos-15":         "darwin/arm64",
		"windows-2025":     "windows/amd64",
	}
	include := workflow.Jobs.VerifyFFmpeg.Strategy.Matrix.Include
	if len(include) != len(wantTargets) {
		t.Fatalf("native FFmpeg matrix has %d entries, want %d", len(include), len(wantTargets))
	}
	for _, entry := range include {
		if want := wantTargets[entry.Runner]; want != entry.Target {
			t.Errorf("runner %q verifies %q, want %q", entry.Runner, entry.Target, want)
		}
		delete(wantTargets, entry.Runner)
	}
	if len(wantTargets) != 0 {
		t.Errorf("native FFmpeg matrix is missing runners: %v", wantTargets)
	}
	if !workflowNeeds(workflow.Jobs.Release.Needs, "verify-ffmpeg") {
		t.Error("tag release can publish without the native FFmpeg matrix")
	}
	if !workflowNeeds(workflow.Jobs.Package.Needs, "verify-ffmpeg") {
		t.Error("dry-run packaging can pass without the native FFmpeg matrix")
	}
}

func workflowNeeds(value any, want string) bool {
	switch needs := value.(type) {
	case string:
		return needs == want
	case []any:
		for _, item := range needs {
			if item == want {
				return true
			}
		}
	}
	return false
}

func workflowStepIndex(steps []struct {
	Name string `yaml:"name"`
	Run  string `yaml:"run"`
}, name string) int {
	for index, step := range steps {
		if step.Name == name {
			return index
		}
	}
	return -1
}

func matchingReleaseGroup(t *testing.T, groups []struct {
	Title  string `yaml:"title"`
	Regexp string `yaml:"regexp"`
}, message string) string {
	t.Helper()
	for _, group := range groups {
		if group.Regexp == "" {
			continue
		}
		pattern, err := regexp.Compile(group.Regexp)
		if err != nil {
			t.Fatalf("compile release-note group %q: %v", group.Title, err)
		}
		if pattern.MatchString(message) {
			return group.Title
		}
	}
	return ""
}
