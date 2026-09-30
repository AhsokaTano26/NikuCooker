package models

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/AhsokaTano26/NikuCooker/internal/database"
)

func TestDownloadRejectsUnsafeMirrorPathsBeforeWriting(t *testing.T) {
	for _, name := range []string{"../../escape.bin", "/absolute.bin", `..\..\escape.bin`, "C:/escape.bin", "nested/../../../escape.bin", "", ".", "nested/../model.bin"} {
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/models/Systran/faster-whisper-tiny" {
					_ = json.NewEncoder(w).Encode(modelInfo{Siblings: []HFFile{{Name: "config.json"}, {Name: name}}})
					return
				}
				requests.Add(1)
				_, _ = w.Write([]byte("downloaded"))
			}))
			defer mirror.Close()
			root := t.TempDir()
			db, err := database.Open(database.Options{Path: filepath.Join(root, "models.db")})
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := database.Migrate(context.Background(), db); err != nil {
				t.Fatal(err)
			}
			service, err := New(Options{DB: db, ModelDir: filepath.Join(root, "models"), Endpoint: mirror.URL})
			if err != nil {
				t.Fatal(err)
			}
			err = service.Download(context.Background(), "asr:tiny", nil)
			if err == nil {
				t.Fatal("unsafe mirror path accepted")
			}
			if requests.Load() != 0 {
				t.Fatalf("download wrote files before validating the complete listing: %d requests", requests.Load())
			}
			if _, err := os.Stat(filepath.Join(root, "models", "escape.bin")); !os.IsNotExist(err) {
				t.Fatalf("mirror escaped model destination: %v", err)
			}
		})
	}
}

func TestModelDownloadsCannotFollowCacheSymlinksOutsideRoot(t *testing.T) {
	for _, link := range []string{"model-directory", "nested-directory", "partial-file"} {
		t.Run(link, func(t *testing.T) {
			root := t.TempDir()
			modelRoot := filepath.Join(root, "models")
			outside := filepath.Join(root, "outside")
			if err := os.MkdirAll(outside, 0755); err != nil {
				t.Fatal(err)
			}
			sentinel := filepath.Join(outside, "model.bin")
			if err := os.WriteFile(sentinel, []byte("keep-me"), 0600); err != nil {
				t.Fatal(err)
			}
			destination := filepath.Join(modelRoot, "asr", "tiny")
			if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
				t.Fatal(err)
			}
			name := "model.bin"
			if link == "model-directory" {
				if err := os.Symlink(outside, destination); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			} else {
				if err := os.MkdirAll(destination, 0755); err != nil {
					t.Fatal(err)
				}
				linkPath := filepath.Join(destination, "model.bin.partial")
				target := sentinel
				if link == "nested-directory" {
					name = "nested/model.bin"
					linkPath = filepath.Join(destination, "nested")
					target = outside
				}
				if err := os.Symlink(target, linkPath); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
			}
			mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/api/models/Systran/faster-whisper-tiny" {
					_ = json.NewEncoder(w).Encode(modelInfo{Siblings: []HFFile{{Name: name}}})
					return
				}
				_, _ = w.Write([]byte("downloaded-weights"))
			}))
			defer mirror.Close()
			db, err := database.Open(database.Options{Path: filepath.Join(root, "models.db")})
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			if _, err := database.Migrate(context.Background(), db); err != nil {
				t.Fatal(err)
			}
			service, err := New(Options{DB: db, ModelDir: modelRoot, Endpoint: mirror.URL})
			if err != nil {
				t.Fatal(err)
			}
			err = service.Download(context.Background(), "asr:tiny", nil)
			content, readErr := os.ReadFile(sentinel)
			if readErr != nil || string(content) != "keep-me" {
				t.Fatalf("download overwrote outside file: %q, %v", content, readErr)
			}
			if err == nil {
				t.Fatal("download followed an escaping cache symlink")
			}
		})
	}
}

func TestModelDownloadsSupportSafeNestedFiles(t *testing.T) {
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/models/Systran/faster-whisper-tiny" {
			_ = json.NewEncoder(w).Encode(modelInfo{Siblings: []HFFile{{Name: "model.bin"}, {Name: "assets/tokenizer.json"}}})
			return
		}
		_, _ = w.Write([]byte("complete-payload"))
	}))
	defer mirror.Close()
	root := t.TempDir()
	db, err := database.Open(database.Options{Path: filepath.Join(root, "models.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	service, err := New(Options{DB: db, ModelDir: filepath.Join(root, "models"), Endpoint: mirror.URL})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Download(context.Background(), "asr:tiny", nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"model.bin", "assets/tokenizer.json"} {
		payload, err := os.ReadFile(filepath.Join(service.Dir(KindASR, "tiny"), filepath.FromSlash(name)))
		if err != nil || string(payload) != "complete-payload" {
			t.Fatalf("safe file not downloaded: %q, %v", payload, err)
		}
	}
}
