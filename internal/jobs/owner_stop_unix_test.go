//go:build darwin || linux || freebsd || netbsd || openbsd

package jobs

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/shirou/gopsutil/v4/process"
)

func TestReconcileStaleProtectsSuspendedOwner(t *testing.T) {
	r := staleRepository(t)
	cmd := exec.Command(os.Args[0], "-test.run=^TestJobOwnerHelper$")
	cmd.Env = append(os.Environ(), "NIKU_JOB_OWNER_HELPER=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	p, err := process.NewProcess(int32(cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	created, err := p.CreateTime()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Process.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	seedStaleJob(t, r, "suspended-owner", "project-a", StatusRunning, now.Add(-time.Hour), nil)
	if _, err := r.db.Write.Exec(`UPDATE jobs SET owner_pid=?,owner_create_time=? WHERE id='suspended-owner'`, cmd.Process.Pid, created); err != nil {
		t.Fatal(err)
	}
	if ids := reconcileStaleForTest(t, r, "", now.Add(-StaleLease)); len(ids) != 0 {
		t.Fatalf("suspended live owner reclaimed: %v", ids)
	}
}
