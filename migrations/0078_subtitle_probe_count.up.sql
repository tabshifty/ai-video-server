-- NULL 表示尚未探测，零表示上次读取文件头没有发现字幕轨。
ALTER TABLE video_cloud_sources ADD COLUMN subtitle_probe_count integer CHECK (subtitle_probe_count >= 0);
