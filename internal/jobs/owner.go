package jobs

import (
	"context"
	"fmt"
	"os"

	"github.com/shirou/gopsutil/v4/process"
)

type jobOwner struct {
	pid     int32
	created int64
}

// CreateOwned records process ownership and claims the project in the same
// insert. Process identity lookup must succeed: an unowned new execution would
// otherwise become eligible for unsafe time-only recovery.
func (r *Repository) CreateOwned(ctx context.Context, job *Job) error {
	pid := int32(os.Getpid())
	p, err := process.NewProcessWithContext(ctx, pid)
	if err != nil {
		return fmt.Errorf("jobs: identify owning process: %w", err)
	}
	created, err := p.CreateTimeWithContext(ctx)
	if err != nil || created <= 0 {
		return fmt.Errorf("jobs: cannot establish owning process creation time: %v", err)
	}
	return r.create(ctx, job, &jobOwner{pid: pid, created: created})
}

// ownerGone deliberately treats inaccessible processes and incomplete identity
// records as alive. Suspended processes still exist and must not lose their
// project merely because their heartbeat could not run.
func ownerGone(ctx context.Context, owner jobOwner) bool {
	if owner.pid <= 0 || owner.created <= 0 {
		return false
	}
	exists, err := process.PidExistsWithContext(ctx, owner.pid)
	if err != nil {
		return false
	}
	if !exists {
		return true
	}
	p, err := process.NewProcessWithContext(ctx, owner.pid)
	if err != nil {
		return false
	}
	created, err := p.CreateTimeWithContext(ctx)
	return err == nil && created > 0 && created != owner.created
}
