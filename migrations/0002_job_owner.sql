-- Retain nullable ownership for existing jobs. New executions identify their
-- process by PID and creation time, so a reused PID cannot impersonate it.
ALTER TABLE jobs ADD COLUMN owner_pid INTEGER;
ALTER TABLE jobs ADD COLUMN owner_create_time INTEGER;
