-- 选择、忽略和发布都持久化，扫描租约与人工编辑版本分别校验。
CREATE TABLE tv_batches(
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 owner_id UUID NOT NULL REFERENCES users ON DELETE CASCADE,
 series_id UUID REFERENCES tv_series ON DELETE SET NULL,
 season INT NOT NULL DEFAULT 0 CHECK(season BETWEEN 0 AND 999),
 revision BIGINT NOT NULL DEFAULT 1,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX tv_batches_owner ON tv_batches(owner_id,updated_at DESC);

CREATE TABLE tv_batch_groups(
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 batch_id UUID NOT NULL REFERENCES tv_batches ON DELETE CASCADE,
 account_id TEXT NOT NULL, source_key TEXT NOT NULL, source TEXT NOT NULL,
 directory TEXT NOT NULL DEFAULT '', name TEXT NOT NULL,
 root BOOLEAN NOT NULL DEFAULT false,
 parent_id UUID REFERENCES tv_batch_groups ON DELETE CASCADE,
 series_id UUID REFERENCES tv_series ON DELETE SET NULL,
 season INT NOT NULL DEFAULT 0 CHECK(season BETWEEN 0 AND 999),
 number_offset INT NOT NULL DEFAULT 0 CHECK(number_offset BETWEEN -9999 AND 9999),
 confirmed BOOLEAN NOT NULL DEFAULT false,
 complete BOOLEAN NOT NULL DEFAULT false,
 watching BOOLEAN NOT NULL DEFAULT false,
 queued BOOLEAN NOT NULL DEFAULT false,
 lease UUID, lease_end TIMESTAMPTZ,
 last_scan TIMESTAMPTZ, scanned INT NOT NULL DEFAULT 0, added INT NOT NULL DEFAULT 0,
 problem TEXT NOT NULL DEFAULT '',
 UNIQUE(batch_id,account_id,source_key)
);
CREATE INDEX tv_group_queue ON tv_batch_groups(last_scan) WHERE watching OR queued OR lease IS NOT NULL;

CREATE TABLE tv_batch_rows(
 id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
 batch_id UUID NOT NULL REFERENCES tv_batches ON DELETE CASCADE,
 group_id UUID NOT NULL REFERENCES tv_batch_groups ON DELETE CASCADE,
 account_id TEXT NOT NULL, file_id TEXT NOT NULL, parent TEXT NOT NULL,
 pick TEXT NOT NULL, sha TEXT NOT NULL, filename TEXT NOT NULL, folder TEXT NOT NULL,
 size BIGINT NOT NULL, duration INT NOT NULL, seen_at TIMESTAMPTZ NOT NULL,
 source TEXT NOT NULL, reason TEXT NOT NULL,
 season INT NOT NULL, number INT NOT NULL, title TEXT NOT NULL DEFAULT '',
 selected BOOLEAN NOT NULL DEFAULT false, ignored BOOLEAN NOT NULL DEFAULT false,
 manual BOOLEAN NOT NULL DEFAULT false, published BOOLEAN NOT NULL DEFAULT false,
 failure TEXT NOT NULL DEFAULT '',
 ordinal BIGSERIAL, UNIQUE(batch_id,account_id,file_id)
);
CREATE INDEX tv_batch_group ON tv_batch_rows(group_id);
CREATE INDEX tv_batch_file ON tv_batch_rows(account_id,file_id) WHERE ignored OR published OR manual;
