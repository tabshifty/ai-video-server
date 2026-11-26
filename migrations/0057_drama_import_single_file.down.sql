ALTER TABLE drama_import_batches DROP CONSTRAINT IF EXISTS drama_import_batches_episode_no_check;
ALTER TABLE drama_import_batches DROP COLUMN IF EXISTS episode_no;
