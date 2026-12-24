import request from './request'

export function tvImports(batch) {
  const base = '/admin/tv/batches/' + batch + '/imports'
  return {
    list: () => request.get(base),
    retry: id => request.post(base + '/' + id + '/retry'),
    magnets: (target, links) => request.post(base + '/magnets', { target, links, confirm: true }, { timeout: 90000 }),
    browse: input => request.post(base + '/share/list', input, { timeout: 60000 }),
    receive: input => request.post(base + '/share/receive', { ...input, confirm: true }, { timeout: 300000 })
  }
}

export function tvImportPending(job) {
  return ['creating', 'receiving', 'waiting', 'downloading', 'scanning'].includes(job.state)
}

export function tvImportLabel(job) {
  const labels = {
    creating: '准备转存目录',
    receiving: '正在转存',
    downloading: '云下载 ' + Math.round(job.progress || 0) + '%',
    download_failed: '下载失败或暂停',
    waiting: job.task_id ? '待扫描' : '待核对转存结果',
    scanning: '核对文件中',
    ready: '已送入配集',
    failed: '待核对',
    expired: '未转存，请重新提交'
  }
  return labels[job.state] || '请刷新'
}
