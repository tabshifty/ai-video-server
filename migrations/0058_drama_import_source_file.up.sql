-- 单文件视频也是一种合法短剧导入源。
ALTER TABLE drama_import_batches DROP CONSTRAINT IF EXISTS drama_import_batches_source_kind_check;

ALTER TABLE drama_import_batches
    ADD CONSTRAINT drama_import_batches_source_kind_check
        CHECK (source_kind IN ('archive','directory','file'));
