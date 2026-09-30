package jobs

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/AhsokaTano26/NikuCooker/internal/database"
	"github.com/shirou/gopsutil/v4/process"
)

func TestJobOwnerHelper(t *testing.T) {
	if os.Getenv("NIKU_JOB_OWNER_HELPER") != "1" {
		return
	}
	time.Sleep(time.Minute)
	os.Exit(0)
}

func TestCreateOwnedPersistsCurrentProcessIdentity(t *testing.T) {
	r := staleRepository(t)
	job := &Job{ID: "owned", ProjectID: "project-a", Kind: KindFull}
	if err := r.CreateOwned(context.Background(), job); err != nil {
		t.Fatal(err)
	}
	var pid int32
	var created int64
	if err := r.db.Read.QueryRow(`SELECT owner_pid, owner_create_time FROM jobs WHERE id='owned'`).Scan(&pid, &created); err != nil {
		t.Fatal(err)
	}
	p, err := process.NewProcess(int32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	want, err := p.CreateTime()
	if err != nil {
		t.Fatal(err)
	}
	if pid != int32(os.Getpid()) || created != want {
		t.Fatalf("wrong owner persisted: pid=%d create=%d, want pid=%d create=%d", pid, created, os.Getpid(), want)
	}
}

func TestCreateOwnedClaimsProjectAcrossRepositoriesAtomically(t *testing.T) {
	first := staleRepository(t)
	db, err := database.Open(database.Options{Path: first.db.Path()})
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	second := NewRepository(db)
	start := make(chan struct{})
	results := make(chan error, 2)
	for i, repo := range []*Repository{first, second} {
		go func(i int, repo *Repository) {
			<-start
			results <- repo.CreateOwned(context.Background(), &Job{ID: []string{"first", "second"}[i], ProjectID: "project-a", Kind: KindFull})
		}(i, repo)
	}
	close(start)
	success, conflict := 0, 0
	for range 2 {
		err := <-results
		if err == nil {
			success++
		} else if errors.Is(err, ErrAlreadyRunning) {
			conflict++
		} else {
			t.Fatal(err)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatalf("claim race: success=%d conflict=%d", success, conflict)
	}
	var count int
	if err := first.db.Read.QueryRow(`SELECT COUNT(*) FROM jobs WHERE project_id='project-a'`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("claim race created %d rows", count)
	}
}

func TestReconcileStalePreservesUnverifiableOwnerIdentity(t *testing.T) {
	r := staleRepository(t)
	now := time.Now().UTC()
	for _, id := range []string{"partial-owner", "invalid-owner"} {
		seedStaleJob(t, r, id, "project-a", StatusRunning, now.Add(-time.Hour), nil)
	}
	if _, err := r.db.Write.Exec(`UPDATE jobs SET owner_pid=? WHERE id='partial-owner'`, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Write.Exec(`UPDATE jobs SET owner_pid=-1,owner_create_time=123 WHERE id='invalid-owner'`); err != nil {
		t.Fatal(err)
	}
	if ids := reconcileStaleForTest(t, r, "", now.Add(-StaleLease)); len(ids) != 0 {
		t.Fatalf("unverifiable owner reclaimed: %v", ids)
	}
}

func TestReconcileStalePreservesLiveOwnerDespiteExpiredHeartbeat(t *testing.T) {
	r := staleRepository(t)
	p, err := process.NewProcess(int32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	created, err := p.CreateTime()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for _, status := range []Status{StatusPending, StatusRunning, StatusPaused} {
		id := "live-" + string(status)
		seedStaleJob(t, r, id, "project-a", status, now.Add(-time.Hour), nil)
		if _, err := r.db.Write.Exec(`UPDATE jobs SET owner_pid=?, owner_create_time=? WHERE id=?`, os.Getpid(), created, id); err != nil {
			t.Fatal(err)
		}
	}
	if ids := reconcileStaleForTest(t, r, "", now.Add(-StaleLease)); len(ids) != 0 {
		t.Fatalf("live owner reclaimed after heartbeat gap: %v", ids)
	}
}

func TestReconcileStaleRecoversDeadOwnerAndReusedPID(t *testing.T) {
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
	now := time.Now().UTC()
	seedStaleJob(t, r, "dead-owner", "project-a", StatusRunning, now.Add(-time.Hour), nil)
	if _, err := r.db.Write.Exec(`UPDATE jobs SET owner_pid=?,owner_create_time=? WHERE id='dead-owner'`, cmd.Process.Pid, created); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	seedStaleJob(t, r, "reused-pid", "project-a", StatusPending, now.Add(-time.Hour), nil)
	current, err := process.NewProcess(int32(os.Getpid()))
	if err != nil {
		t.Fatal(err)
	}
	currentTime, err := current.CreateTime()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Write.Exec(`UPDATE jobs SET owner_pid=?,owner_create_time=? WHERE id='reused-pid'`, os.Getpid(), currentTime-1000); err != nil {
		t.Fatal(err)
	}
	ids := reconcileStaleForTest(t, r, "", now.Add(-StaleLease))
	if len(ids) != 2 {
		t.Fatalf("dead/reused owners not recovered: %v", ids)
	}
}
