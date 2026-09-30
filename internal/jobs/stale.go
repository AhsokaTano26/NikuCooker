package jobs

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// StaleLease is deliberately longer than the ten-second heartbeat interval.
// A second process must not mistake another live execution for an orphan.
const StaleLease = 2 * time.Minute

// ReconcileStale releases only expired active job leases. An empty projectID
// checks all projects. Owned jobs additionally require proof that their process
// exited; only legacy unowned jobs use the heartbeat grace period alone.
// Conditional writes recheck leases and ownership after process inspection.
// Job and unfinished stage outcomes are committed together.
func (r *Repository) ReconcileStale(ctx context.Context, projectID string, cutoff time.Time) ([]string, error) {
	query := `SELECT id, owner_pid, owner_create_time FROM jobs
		WHERE status IN ('pending','running','paused')
		AND COALESCE(heartbeat_at, started_at, created_at) < ?`
	args := []any{formatTime(cutoff.UTC())}
	if projectID != "" {
		query += " AND project_id = ?"
		args = append(args, projectID)
	}
	rows, err := r.db.Read.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("jobs: reclaim expired leases: %w", err)
	}
	type candidate struct {
		id    string
		owner *jobOwner
	}
	var candidates []candidate
	for rows.Next() {
		var item candidate
		var pid, created sql.NullInt64
		if err := rows.Scan(&item.id, &pid, &created); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("jobs: read reclaimed lease: %w", err)
		}
		if pid.Valid || created.Valid {
			// A partial or invalid identity cannot establish that the owner died.
			if !pid.Valid || !created.Valid || pid.Int64 <= 0 || pid.Int64 > 1<<31-1 || created.Int64 <= 0 {
				continue
			}
			item.owner = &jobOwner{pid: int32(pid.Int64), created: created.Int64}
		}
		candidates = append(candidates, item)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("jobs: finish reclaiming leases: %w", err)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("jobs: read reclaimed leases: %w", err)
	}
	eligible := candidates[:0]
	for _, item := range candidates {
		if item.owner == nil || ownerGone(ctx, *item.owner) {
			eligible = append(eligible, item)
		}
	}
	if len(eligible) == 0 {
		return nil, ctx.Err()
	}
	tx, err := r.db.Write.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("jobs: begin stale reconciliation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	now := formatTime(time.Now().UTC())
	var reclaimed []string
	for _, item := range eligible {
		query := `UPDATE jobs SET status = 'failed', error_code = ?, error_message = ?, finished_at = ?
			WHERE id = ? AND status IN ('pending','running','paused')
			AND COALESCE(heartbeat_at, started_at, created_at) < ?`
		args := []any{CodeInterrupted, "the previous execution was interrupted", now, item.id, formatTime(cutoff.UTC())}
		if item.owner == nil {
			query += ` AND owner_pid IS NULL AND owner_create_time IS NULL`
		} else {
			query += ` AND owner_pid = ? AND owner_create_time = ?`
			args = append(args, item.owner.pid, item.owner.created)
		}
		result, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("jobs: reclaim stale job %s: %w", item.id, err)
		}
		count, err := result.RowsAffected()
		if err != nil {
			return nil, fmt.Errorf("jobs: read stale job update: %w", err)
		}
		if count == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE stages SET status = 'failed', error_code = ?, error_message = ?, finished_at = ?
			WHERE job_id = ? AND status IN ('pending','running')`, CodeInterrupted,
			"the previous execution was interrupted", now, item.id); err != nil {
			return nil, fmt.Errorf("jobs: reconcile stale stages of %s: %w", item.id, err)
		}
		reclaimed = append(reclaimed, item.id)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("jobs: commit stale reconciliation: %w", err)
	}
	return reclaimed, nil
}
