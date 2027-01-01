-- 115 的单个文件名可包含斜杠，展示路径不能用于还原文件身份。
ALTER TABLE cloud_magnet_files ADD COLUMN ltx_file_name text NOT NULL DEFAULT '';
