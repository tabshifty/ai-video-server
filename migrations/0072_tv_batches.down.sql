DO $$ BEGIN
 IF EXISTS(SELECT FROM tv_batches) THEN
   RAISE EXCEPTION '配集批次含人工决定，请先备份并保留数据';
 END IF;
END $$;
DROP TABLE tv_batch_rows,tv_batch_groups,tv_batches;
