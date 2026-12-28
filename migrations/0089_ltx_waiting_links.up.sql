ALTER TABLE ltx_entries DROP CONSTRAINT ltx_entries_state_check;
ALTER TABLE ltx_entries ADD CONSTRAINT ltx_entries_state_check CHECK (
    state IN ('unchecked','available','matched','review','queued','downloading','blocked','failed','linked','ignored','waiting_links')
);

-- 旧版空字段与坏链接的占位完全相同。按 CSV 的 14 列顺序和零字节分隔符
-- 重建空 links 行，只有摘要吻合才移除占位。无法还原的行留给下一版完整快照。
WITH verified AS (
    DELETE FROM ltx_links l USING ltx_resources r
    WHERE l.resource_id=r.id AND l.active AND l.info_hash='' AND l.error='链接格式或协议无效'
      AND NOT EXISTS (SELECT FROM ltx_links other WHERE other.resource_id=r.id AND other.active AND other.id<>l.id)
      AND r.row_hash=(
        SELECT encode(sha256(string_agg(convert_to(coalesce(value,''),'UTF8'), '\x00'::bytea ORDER BY pos)), 'hex')
        FROM unnest(ARRAY[r.code,r.title,r.title_zh,r.actors,to_char(r.date,'YYYY-MM-DD'),r.maker,
            r.cover,r.url,to_char(r.score,'FM0.00'),r.votes::text,'',r.shot,to_char(r.added_at,'YYYY-MM-DD'),r.director])
            WITH ORDINALITY AS fields(value,pos)
      )
    RETURNING l.resource_id
)
UPDATE ltx_entries e SET state='waiting_links',reason='上游暂未提供下载链接',retry_new_links=false,
    revision=revision+1,updated_at=now()
FROM verified v WHERE e.resource_id=v.resource_id AND e.task_id IS NULL AND e.link_id IS NULL
  AND e.video_id IS NULL AND e.lease IS NULL AND e.charged_date IS NULL
  AND (e.state='available' OR (e.state='failed' AND e.reason='没有未尝试的有效来源'))
  AND NOT EXISTS (SELECT FROM ltx_attempts a WHERE a.resource_id=e.resource_id);
