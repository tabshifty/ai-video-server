// 文本只提供排查线索。重试资格由服务端核对最新任务和视频状态。
const rules = [
  [/no space left|disk quota|空间不足/i, '空间不足', '检查输出卷的可用空间和配额，释放空间后再重试。'],
  [/permission denied|read-only file system|权限不足/i, '读写权限', '确认转码进程能读取原片并写入输出目录。'],
  [/no such file|file not found|not exist|文件不存在|找不到文件/i, '文件缺失', '检查存储卷是否挂载、源文件和转码工具路径是否可读。'],
  [/重新上传|视频数据缺失|moov atom not found/i, '源文件异常', '核对文件完整性，修复或重新上传原片后再试。'],
  [/file already closed|进度管道/i, '进度读取', '核对视频当前状态和输出文件，先试播，再决定是否重转。'],
  [/长时间无进度|停滞/, '进度停滞', '核对工作进程、磁盘挂载及上次进度时间。'],
  [/timeout|timed out|deadline exceeded|超时/i, '处理超时', '检查外盘响应、系统负载和网络，确认任务停止后再试。'],
  [/ffprobe|probe|探测/i, '媒体探测', '检查源文件完整性及 ffprobe 是否能识别音视频轨道。'],
  [/ffmpeg|codec|转码|编码/i, '转码处理', '核对编码格式、转码日志与输出目录，确认原因消除后再试。']
]

export function taskDiagnosis(row) {
  const match = rules.find(([pattern]) => pattern.test(row.error || ''))
  return match ? { label: match[1], advice: match[2] }
    : { label: '其他失败', advice: '按任务 ID、视频 ID 和开始时间核对工作进程日志。' }
}

export function taskFailures(rows) {
  const groups = new Map()
  for (const row of rows) {
    if (row.status !== 'failed') continue
    const diagnosis = taskDiagnosis(row)
    const group = groups.get(diagnosis.label) || { ...diagnosis, count: 0 }
    group.count++
    groups.set(group.label, group)
  }
  return [...groups.values()].sort((a, b) => b.count - a.count)
}
