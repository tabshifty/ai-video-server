-- 回滚会删除单文件导入批次记录，文件本身不受影响。
DELETE FROM drama_import_batches WHERE source_kind = 'file';

ALTER TABLE drama_import_batches DROP CONSTRAINT IF EXISTS drama_import_batches_source_kind_check;

ALTER TABLE drama_import_batches
    ADD CONSTRAINT drama_import_batches_source_kind_check
        CHECK (source_kind IN ('archive','directory'));
