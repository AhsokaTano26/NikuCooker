package database

import (
	"context"
	"database/sql"
	"testing"
)

func TestOwnerMigrationPreservesExistingJobs(t *testing.T) {
	ctx := context.Background()
	db := openTestDB(t)
	if _, err := db.Write.ExecContext(ctx, createMigrationsTable); err != nil {
		t.Fatal(err)
	}
	available, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	if err := applyOne(ctx, db, available[0]); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Write.ExecContext(ctx, `INSERT INTO projects(id,name,source_path,source_language,target_language,created_at,updated_at) VALUES('p','p','media.mp4','ja','en','now','now')`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Write.ExecContext(ctx, `INSERT INTO jobs(id,project_id,kind,status,created_at) VALUES('legacy','p','full','running','now')`); err != nil {
		t.Fatal(err)
	}
	applied, err := Migrate(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	if applied != 1 {
		t.Fatalf("upgrade applied %d migrations, want the owner migration", applied)
	}
	var status string
	var pid, created sql.NullInt64
	if err := db.Read.QueryRowContext(ctx, `SELECT status,owner_pid,owner_create_time FROM jobs WHERE id='legacy'`).Scan(&status, &pid, &created); err != nil {
		t.Fatal(err)
	}
	if status != "running" || pid.Valid || created.Valid {
		t.Fatalf("legacy job changed: status=%s owner=%v,%v", status, pid, created)
	}
}
