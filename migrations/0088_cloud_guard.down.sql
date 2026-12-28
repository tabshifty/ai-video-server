DROP VIEW IF EXISTS cloud_guard_ltx;
DROP TABLE IF EXISTS cloud_guard_leases;
DROP TABLE IF EXISTS cloud_guard;
ALTER TABLE cloud_download_tasks DROP COLUMN IF EXISTS guard_transfer;
