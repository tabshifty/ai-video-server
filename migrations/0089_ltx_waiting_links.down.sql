-- 恢复旧版空字段的占位方式，保留原队列、目录和首次发现时间。
INSERT INTO ltx_links(resource_id,error)
SELECT r.id,'链接格式或协议无效' FROM ltx_resources r
WHERE r.row_hash<>'' AND NOT EXISTS (SELECT FROM ltx_links l WHERE l.resource_id=r.id AND l.active);

UPDATE ltx_entries SET state=CASE WHEN origin='' THEN 'available' ELSE 'failed' END,
    reason=CASE WHEN origin='' THEN '' ELSE '没有未尝试的有效来源' END,
    retry_new_links=(origin<>''),revision=revision+1,updated_at=now()
WHERE state='waiting_links';

ALTER TABLE ltx_entries DROP CONSTRAINT ltx_entries_state_check;
ALTER TABLE ltx_entries ADD CONSTRAINT ltx_entries_state_check CHECK (
    state IN ('unchecked','available','matched','review','queued','downloading','blocked','failed','linked','ignored')
);
