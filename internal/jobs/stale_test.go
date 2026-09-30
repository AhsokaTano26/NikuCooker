package jobs

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/AhsokaTano26/NikuCooker/internal/database"
)

func staleRepository(t *testing.T) *Repository {
	t.Helper()
	db, err := database.Open(database.Options{Path: filepath.Join(t.TempDir(), "stale.db")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := database.Migrate(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"project-a", "project-b"} {
		if _, err := db.Write.Exec(`INSERT INTO projects(id,name,source_path,source_language,target_language,created_at,updated_at) VALUES(?,?,'source.mp4','ja','en','now','now')`, id, id); err != nil {
			t.Fatal(err)
		}
	}
	return NewRepository(db)
}

func seedStaleJob(t *testing.T, r *Repository, id, projectID string, status Status, created time.Time, heartbeat *time.Time) {
	t.Helper()
	if _, err := r.db.Write.Exec(`INSERT INTO jobs(id,project_id,kind,status,created_at,started_at,heartbeat_at) VALUES(?,?,'full',?,?,NULL,?)`, id, projectID, string(status), formatTime(created), nullableTime(heartbeat)); err != nil {
		t.Fatal(err)
	}
	for i, status := range []string{"pending", "running", "completed"} {
		if err := r.UpsertStageRun(context.Background(), StageRun{JobID: id, ProjectID: projectID, Name: status, Ordinal: i + 1, Status: status, Attempt: 1}); err != nil {
			t.Fatal(err)
		}
	}
}

func reconcileStaleForTest(t *testing.T, r *Repository, projectID string, cutoff time.Time) []string {
	t.Helper()
	ids, err := r.ReconcileStale(context.Background(), projectID, cutoff)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func TestReconcileStaleReclaimsAllExpiredActiveStates(t *testing.T) {
	r := staleRepository(t)
	now := time.Now().UTC()
	for _, status := range []Status{StatusPending, StatusRunning, StatusPaused} {
		seedStaleJob(t, r, string(status), "project-a", status, now.Add(-3*time.Minute), nil)
	}
	ids := reconcileStaleForTest(t, r, "project-a", now.Add(-2*time.Minute))
	if len(ids) != 3 {
		t.Fatalf("expired jobs not all reconciled: %v", ids)
	}
	for _, id := range ids {
		job, err := r.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if job.Status != StatusFailed || job.ErrorCode != CodeInterrupted || job.FinishedAt == nil {
			t.Fatalf("incomplete reclaimed job: %+v", job)
		}
		stages, err := r.StageRuns(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		for _, stage := range stages {
			if stage.Name == "completed" {
				if stage.Status != "completed" {
					t.Fatal("completed stage was changed")
				}
				continue
			}
			if stage.Status != "failed" || stage.ErrorCode != CodeInterrupted || stage.FinishedAt == nil {
				t.Fatalf("job and stage reconciliation diverged: %+v", stage)
			}
		}
	}
	if ids := reconcileStaleForTest(t, r, "", now.Add(-2*time.Minute)); len(ids) != 0 {
		t.Fatalf("reclaimed jobs reconciled twice: %v", ids)
	}
}

func TestReconcileStalePreservesFreshExternalJobsAndHeartbeats(t *testing.T) {
	r := staleRepository(t)
	now := time.Now().UTC()
	for _, status := range []Status{StatusPending, StatusRunning, StatusPaused} {
		seedStaleJob(t, r, "fresh-"+string(status), "project-a", status, now, nil)
	}
	seedStaleJob(t, r, "old-fresh-heartbeat", "project-a", StatusRunning, now.Add(-time.Hour), &now)
	seedStaleJob(t, r, "fresh-started", "project-a", StatusRunning, now.Add(-time.Hour), nil)
	if _, err := r.db.Write.Exec(`UPDATE jobs SET started_at=? WHERE id='fresh-started'`, formatTime(now)); err != nil {
		t.Fatal(err)
	}
	if ids := reconcileStaleForTest(t, r, "", now.Add(-2*time.Minute)); len(ids) != 0 {
		t.Fatalf("fresh external jobs reclaimed: %v", ids)
	}
	for _, id := range []string{"fresh-pending", "fresh-running", "fresh-paused", "old-fresh-heartbeat", "fresh-started"} {
		job, err := r.Get(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if job.Status.Terminal() {
			t.Fatalf("fresh job changed to terminal: %+v", job)
		}
		stages, err := r.StageRuns(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		for _, stage := range stages {
			if stage.Name != "completed" && stage.Status != stage.Name {
				t.Fatalf("fresh job's stage modified: %+v", stage)
			}
		}
	}
}

func TestReconcileStaleHonoursProjectScopeAndHeartbeatRenewal(t *testing.T) {
	r := staleRepository(t)
	now := time.Now().UTC()
	old := now.Add(-time.Hour)
	seedStaleJob(t, r, "renewed", "project-a", StatusRunning, old, &old)
	seedStaleJob(t, r, "other-project", "project-b", StatusRunning, old, nil)
	if err := r.Heartbeat(context.Background(), "renewed"); err != nil {
		t.Fatal(err)
	}
	if ids := reconcileStaleForTest(t, r, "project-a", now.Add(-2*time.Minute)); len(ids) != 0 {
		t.Fatalf("fresh heartbeat lost or scope ignored: %v", ids)
	}
	ids := reconcileStaleForTest(t, r, "", now.Add(-2*time.Minute))
	if len(ids) != 1 || ids[0] != "other-project" {
		t.Fatalf("wrong scoped reconciliation: %v", ids)
	}
}

func TestReconcileStaleRollsBackJobWhenStageUpdateFails(t *testing.T) {
	r := staleRepository(t)
	now := time.Now().UTC()
	seedStaleJob(t, r, "rollback", "project-a", StatusRunning, now.Add(-time.Hour), nil)
	if _, err := r.db.Write.Exec(`CREATE TRIGGER reject_stale_stage BEFORE UPDATE ON stages
		WHEN OLD.job_id = 'rollback' BEGIN SELECT RAISE(ABORT, 'stage update rejected'); END`); err != nil {
		t.Fatal(err)
	}
	ids, err := r.ReconcileStale(context.Background(), "project-a", now.Add(-StaleLease))
	if err == nil || len(ids) != 0 {
		t.Fatalf("partial reconciliation reported committed: ids=%v err=%v", ids, err)
	}
	job, err := r.Get(context.Background(), "rollback")
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != StatusRunning || job.FinishedAt != nil {
		t.Fatalf("job update survived failed stage transaction: %+v", job)
	}
	stages, err := r.StageRuns(context.Background(), "rollback")
	if err != nil {
		t.Fatal(err)
	}
	for _, stage := range stages {
		if stage.Status != stage.Name {
			t.Fatalf("stage update partially survived rollback: %+v", stage)
		}
	}
}
