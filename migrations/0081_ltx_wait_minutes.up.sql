ALTER TABLE ltx_settings
 ADD COLUMN wait_minutes int NOT NULL DEFAULT 15 CHECK (wait_minutes BETWEEN 1 AND 1440);
