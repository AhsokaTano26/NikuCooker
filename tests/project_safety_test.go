package tests

import (
	"context"
	"net/http"
	"testing"

	"github.com/AhsokaTano26/NikuCooker/internal/jobs"
)

func TestDeleteRunningProjectIsRefused(t *testing.T) {
	for _, deleteFiles := range []string{"false", "true"} {
		t.Run(deleteFiles, func(t *testing.T) {
			h := newAPIHarness(t)
			id := h.seedProject("running")
			if _, err := h.app.Scheduler.Begin(context.Background(), id, "active-job"); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { h.app.Scheduler.Finish(id) })
			status, _, raw := h.request("DELETE", "/api/v1/projects/"+id+"?confirm=true&delete_files="+deleteFiles, nil)
			if status != http.StatusConflict {
				t.Errorf("delete running project status=%d want 409: %s", status, raw)
			}
			if _, err := h.app.Projects.Get(context.Background(), id); err != nil {
				t.Fatalf("running project lost: %v", err)
			}
			h.app.Scheduler.Finish(id)
			status, _, raw = h.request("DELETE", "/api/v1/projects/"+id+"?confirm=true&delete_files="+deleteFiles, nil)
			if status != http.StatusNoContent {
				t.Fatalf("delete idle project status=%d: %s", status, raw)
			}
		})
	}
}

func TestDeleteProjectOwnedByAnotherCoreIsRefused(t *testing.T) {
	for _, state := range []jobs.Status{jobs.StatusPending, jobs.StatusRunning, jobs.StatusPaused} {
		t.Run(string(state), func(t *testing.T) {
			h := newAPIHarness(t)
			id := h.seedProject("external-run")
			job := &jobs.Job{ID: "external-job", ProjectID: id, Kind: jobs.KindFull, Status: state}
			if err := h.app.Jobs.Create(context.Background(), job); err != nil {
				t.Fatal(err)
			}
			status, _, raw := h.request("DELETE", "/api/v1/projects/"+id+"?confirm=true&delete_files=true", nil)
			if status != http.StatusConflict {
				t.Fatalf("external active job ignored: status=%d body=%s", status, raw)
			}
			if _, err := h.app.Projects.Get(context.Background(), id); err != nil {
				t.Fatal(err)
			}
		})
	}
}
