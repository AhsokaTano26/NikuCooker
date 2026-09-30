package app

import (
	"context"
	"errors"
	"time"

	"github.com/AhsokaTano26/NikuCooker/internal/jobs"
)

// The execution heartbeat runs every ten seconds. A two-minute grace period
// tolerates delayed writes while allowing interrupted jobs to be recovered.
const interruptedJobGrace = jobs.StaleLease

func (a *App) recoverInterruptedJobs(ctx context.Context, projectID string) error {
	if projectID == "" {
		rows, err := a.db.Read.QueryContext(ctx, `SELECT DISTINCT project_id FROM jobs WHERE status IN ('pending','running','paused')`)
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		if err := rows.Close(); err != nil {
			return err
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			err := a.Scheduler.WithIdle(id, func() error { return a.recoverInterruptedJobs(ctx, id) })
			if err != nil && !errors.Is(err, jobs.ErrAlreadyRunning) {
				return err
			}
		}
		return nil
	}
	ids, err := a.Jobs.ReconcileStale(ctx, projectID, time.Now().Add(-interruptedJobGrace))
	if err != nil {
		return err
	}
	if len(ids) > 0 {
		a.log.Info("recovered jobs without a recent heartbeat", "job_ids", ids)
	}
	return nil
}

func (a *App) hasActiveJob(ctx context.Context, projectID string) (bool, error) {
	var active bool
	err := a.db.Read.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM jobs WHERE project_id = ? AND status IN ('pending','running','paused'))`, projectID).Scan(&active)
	return active, err
}

// DeleteProject refuses to remove a project owned by an execution. The idle
// check and deletion share the scheduler lock with execution startup.
func (a *App) DeleteProject(ctx context.Context, projectID string, deleteFiles bool) error {
	return a.Scheduler.WithIdle(projectID, func() error {
		if err := a.recoverInterruptedJobs(ctx, projectID); err != nil {
			return err
		}
		return a.Projects.Delete(ctx, projectID, deleteFiles)
	})
}
