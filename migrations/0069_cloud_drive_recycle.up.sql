-- 网盘选择器里的文件未必有云下载任务，按账号和文件独立记录最近一次回收操作。
CREATE TABLE cloud_drive_recycle (
    account_id TEXT NOT NULL,
    file_id TEXT NOT NULL,
    parent_id TEXT NOT NULL,
    requested_by UUID NOT NULL,
    requested_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    status TEXT NOT NULL CHECK (status IN ('deleting', 'deleted', 'failed')),
    finished_at TIMESTAMPTZ,
    PRIMARY KEY (account_id, file_id)
);
