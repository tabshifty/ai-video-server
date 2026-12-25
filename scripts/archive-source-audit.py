#!/usr/bin/env python3
"""只读巡检受管视频目录中的孤立源文件，仅列出需要人工复核的候选。"""

import argparse
import os
import re
import shutil
import stat
import subprocess
import sys
import time
from pathlib import Path

UUID_PATTERN = r"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}"
# 只让 UUID 离开数据库。兼容旧版相对路径、不同存储根、跨视频路径引用。
SQL = rf"""
WITH paths(p) AS (
  SELECT unnest(ARRAY[original_path,transcoded_path,thumbnail_path]) FROM videos
  UNION ALL SELECT unnest(ARRAY[input_path,original_path,output_path]) FROM video_rotation_jobs
  UNION ALL SELECT source_path FROM cloud_download_imports
  UNION ALL SELECT source_path FROM drama_import_batches
  UNION ALL SELECT file_path FROM archive_import_files
), owners AS (
  SELECT (regexp_match(lower(replace(p,chr(92),'/')),
         '(?:^|/)({UUID_PATTERN})/source-original[.][^/]+$'))[1] AS owner_id
  FROM paths WHERE p ILIKE '%source-original.%'
)
SELECT id::text FROM videos
UNION SELECT owner_id FROM owners WHERE owner_id IS NOT NULL;
"""


def references():
    docker = shutil.which("docker") or str(Path.home() / ".orbstack/bin/docker")
    container = os.environ.get("POSTGRES_CONTAINER", "video_server_postgres")
    if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9_.-]*", container):
        raise ValueError("容器名称无效")
    result = subprocess.run(
        [docker, "exec", "-e", "PGOPTIONS=-c default_transaction_read_only=on",
         container, "psql", "-XqAt", "-v", "ON_ERROR_STOP=1", "-U", "video",
         "-d", "video_server", "-c", SQL],
        capture_output=True, text=True, timeout=90, check=True,
    )
    ids = set(result.stdout.splitlines())
    if not ids or any(not re.fullmatch(UUID_PATTERN, value) for value in ids):
        raise ValueError("数据库没有返回有效的视频编号")
    return ids


def changed_at(info):
    return max(info.st_mtime, info.st_ctime, getattr(info, "st_birthtime", 0))


def candidates(root, known, cutoff):
    videos = root / "videos"
    if not root.is_absolute() or videos.resolve(strict=True) != videos:
        raise ValueError("请使用实际存储根的绝对路径")
    with os.scandir(videos) as folders:
        for folder in folders:
            owner = folder.name.lower()
            if owner in known or not re.fullmatch(UUID_PATTERN, owner):
                continue
            if not folder.is_dir(follow_symlinks=False):
                continue
            if changed_at(folder.stat(follow_symlinks=False)) > cutoff:
                continue
            with os.scandir(folder.path) as files:
                for item in files:
                    if not re.fullmatch(r"source-original\.[A-Za-z0-9]+", item.name):
                        continue
                    info = item.stat(follow_symlinks=False)
                    if (stat.S_ISREG(info.st_mode) and info.st_nlink == 1
                            and changed_at(info) <= cutoff):
                        yield owner, info.st_size


def main():
    args = argparse.ArgumentParser(description=__doc__)
    args.add_argument("--storage-root", type=Path, required=True, help="实际 STORAGE_ROOT 绝对路径")
    args.add_argument("--min-age-hours", type=int, default=24, help="目录和文件均需保持未变化的小时数，默认 24")
    args.add_argument("--list", action="store_true", help="额外输出待核对目录的 UUID 和文件大小")
    opts = args.parse_args()
    if opts.min_age_hours < 1:
        args.error("巡检时间至少为 1 小时")
    print(time.strftime("%Y-%m-%d %H:%M:%S %z"), "开始只读巡检", flush=True)
    try:
        cutoff = time.time() - opts.min_age_hours * 3600
        found = list(candidates(opts.storage_root, references(), cutoff))
        if found:
            current = references()
            found = [row for row in found if row[0] not in current]
    except (OSError, ValueError, subprocess.SubprocessError):
        print("巡检未完成，未生成候选清单。请检查外盘路径、访问权限及 PostgreSQL 容器。", file=sys.stderr)
        return 1
    if opts.list:
        for owner, size in sorted(found):
            print(f"{owner}\t{size} 字节")
    print(f"待复核源文件 {len(found)} 个，共 {sum(size for _, size in found)} 字节。未修改文件或数据库。")
    return 0


if __name__ == "__main__":
    sys.exit(main())
