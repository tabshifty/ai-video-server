DO $$ BEGIN
 IF EXISTS (SELECT FROM tv_import_jobs) THEN
   RAISE EXCEPTION '转存核对记录非空，请保留结果和防重信息，仅回退程序';
 END IF;
END $$;
DROP TABLE tv_import_jobs;
