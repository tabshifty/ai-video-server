-- 只在替换、删除草稿或淘汰版本的事务中写入，迁移本身不清理安装包。
CREATE TABLE IF NOT EXISTS app_apk_cleanup (
    client_type TEXT NOT NULL CHECK (client_type IN ('android_tv', 'android_phone')),
    version_code BIGINT NOT NULL CHECK (version_code > 0),
    stored_path TEXT NOT NULL CHECK (length(trim(stored_path)) > 0),
    PRIMARY KEY (client_type, stored_path)
);
