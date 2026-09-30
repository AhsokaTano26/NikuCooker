package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/AhsokaTano26/NikuCooker/internal/artifact"
	"github.com/AhsokaTano26/NikuCooker/internal/jobs"
)

func TestRepeatedRunPreservesActiveArtifact(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		background, external bool
	}{
		{"Run", false, false}, {"Start", true, false}, {"ExternalRun", false, true}, {"ExternalStart", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, id := outputsHarness(t)
			writer, err := a.Artifacts.For(id).Begin(artifact.KeyInputs{Stage: "asr", StageVersion: "1", CodeRevision: "safety-test"})
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(writer.Dir(), "asr.json")
			if err := os.WriteFile(path, []byte("active work"), 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.external {
				if err := a.Jobs.Create(context.Background(), &jobs.Job{ID: "active-job", ProjectID: id, Kind: jobs.KindFull, Status: jobs.StatusRunning}); err != nil {
					t.Fatal(err)
				}
			} else {
				if _, err := a.Scheduler.Begin(context.Background(), id, "active-job"); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { a.Scheduler.Finish(id) })
			}
			if tc.background {
				_, err = a.Start(context.Background(), RunOptions{ProjectID: id})
			} else {
				_, err = a.Run(context.Background(), RunOptions{ProjectID: id})
			}
			if !errors.Is(err, jobs.ErrAlreadyRunning) {
				t.Errorf("repeat run error = %v, want already running", err)
			}
			if content, err := os.ReadFile(path); err != nil || string(content) != "active work" {
				t.Fatalf("repeat run destroyed active output: content=%q error=%v", content, err)
			}
		})
	}
}

func TestDeleteRecoversAbandonedJobs(t *testing.T) {
	for _, status := range []jobs.Status{jobs.StatusPending, jobs.StatusRunning, jobs.StatusPaused} {
		t.Run(string(status), func(t *testing.T) {
			a, id := outputsHarness(t)
			ctx := context.Background()
			job := &jobs.Job{ID: "abandoned-job", ProjectID: id, Kind: jobs.KindFull, Status: status, CreatedAt: time.Now().Add(-3 * time.Minute)}
			if err := a.Jobs.Create(ctx, job); err != nil {
				t.Fatal(err)
			}
			if err := a.DeleteProject(ctx, id, true); err != nil {
				t.Fatalf("abandoned %s job prevents deletion: %v", status, err)
			}
		})
	}
}

func TestFailedPreparationReleasesProject(t *testing.T) {
	a, id := outputsHarness(t)
	if _, err := a.Start(context.Background(), RunOptions{ProjectID: id}); err == nil {
		t.Fatal("project without media unexpectedly started")
	}
	if job, running := a.Scheduler.Running(id); running {
		t.Fatalf("failed preparation left project owned by %s", job)
	}
	if err := a.DeleteProject(context.Background(), id, true); err != nil {
		t.Fatalf("failed preparation prevented deleting project: %v", err)
	}
}

func TestRecoverySkipsLocalExecution(t *testing.T) {
	a, id := outputsHarness(t)
	ctx := context.Background()
	job := &jobs.Job{ID: "local-job", ProjectID: id, Kind: jobs.KindFull, Status: jobs.StatusRunning, CreatedAt: time.Now().Add(-3 * time.Minute)}
	if err := a.Jobs.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Scheduler.Begin(ctx, id, job.ID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Scheduler.Finish(id) })
	if err := a.recoverInterruptedJobs(ctx, ""); err != nil {
		t.Fatal(err)
	}
	stored, err := a.Jobs.Get(ctx, job.ID)
	if err != nil || stored.Status != jobs.StatusRunning {
		t.Fatalf("local execution recovered: job=%v err=%v", stored, err)
	}
}

func TestStartupRecoversOldUnownedJob(t *testing.T) {
	a, id := outputsHarness(t)
	ctx := context.Background()
	job := &jobs.Job{ID: "old-process-job", ProjectID: id, Kind: jobs.KindFull, Status: jobs.StatusPending, CreatedAt: time.Now().Add(-3 * time.Minute)}
	if err := a.Jobs.Create(ctx, job); err != nil {
		t.Fatal(err)
	}
	reopened, err := New(ctx, Options{ConfigPath: a.configPath, Flags: a.flags, Environ: []string{}, CodeRevision: a.codeRevision, Log: a.log})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	stored, err := reopened.Jobs.Get(ctx, job.ID)
	if err != nil || stored.Status != jobs.StatusFailed || stored.ErrorCode != jobs.CodeInterrupted {
		t.Fatalf("startup left old job active: job=%v err=%v", stored, err)
	}
}
