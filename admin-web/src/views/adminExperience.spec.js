import { describe, expect, it } from 'vitest'
import { playbackGroups, playbackAdvice } from '../components/playbackErrors'
import { taskDiagnosis, taskFailures } from './taskDiagnostics'
import { scrapeBlocker } from './scrapePreview.helpers'
import { imageTotalScope } from './imageManage.helpers'
import { adminShellNavItems, searchMenuItems } from '../components/base/commandPalette.helpers'

describe('后台排障与范围', () => {
  it('只聚合已加载的错误，区分服务器取流和 TV 端的同一状态码', () => {
    const cloud = { http_status: 502, code: 'CLOUD_SEGMENT', entry: 'cloud', video_id: 'a' }
    const tv = { ...cloud, entry: 'long', code: 'ERROR_CODE_IO_BAD_HTTP_STATUS' }
    const groups = playbackGroups([cloud, tv, { ...cloud, video_id: 'b' }])
    expect(groups.map(g => g.count)).toEqual([2, 1])
    expect(groups[0].label).toContain('分片')
    expect(groups[0].label).toContain('502')
    expect(playbackAdvice(cloud)).toContain('画质')
    expect(playbackAdvice(tv)).toContain('同片')
    expect(playbackGroups([])).toEqual([])
  })
  it('本页仅统计失败行，优先识别具体原因，不根据进度宣称恢复', () => {
    expect(taskDiagnosis({ failure_kind: 'source_damage', error: 'ffprobe failed' }).label).toBe('源文件异常')
    expect(taskDiagnosis({ failure_kind: 'validation', error: 'ffmpeg' }).label).toBe('成片校验')
    expect(taskDiagnosis({ failure_kind: 'unknown', error: 'permission denied' }).label).toBe('读写权限')
    const failed = {status: 'failed', error: 'ffprobe: no such file or directory'}
    expect(taskDiagnosis(failed).label).toContain('文件')
    expect(taskDiagnosis({ error: 'ffprobe: invalid data found' }).label).toContain('探测')
    expect(taskDiagnosis({ error: 'ffmpeg: no space left on device' }).label).toContain('空间')
    expect(taskDiagnosis({ error: '转码任务长时间无进度' }).label).toContain('停滞')
    expect(taskDiagnosis({ error: 'file already closed' }).advice).toContain('核对')
    expect(taskFailures([failed, failed, { ...failed, status: 'success' }])).toMatchObject([{count: 2}])
  })
  it('默认只查启用图片，清除启用条件才可能是全库', () => {
    expect(imageTotalScope({active: '1'})).toContain('启用')
    expect(imageTotalScope({active: ''})).toBe('全库')
    expect(imageTotalScope({active: '', q: '样本'})).toContain('筛选')
    expect(imageTotalScope({active: '0'})).toContain('停用')
  })
  it('允许标题单独查询，写入必须选择候选且目标一致', () => {
    const videoID = '12345678-aaaa-1234-aaaa-123456789abc'
    const form = {type:'movie', video_id:videoID, title:'电影'}
    const edit = {video_id:videoID, tmdb_id:22}
    expect(scrapeBlocker({title:'  '})).toContain('标题')
    expect(scrapeBlocker({title:'电影'})).toBe('')
    expect(scrapeBlocker({video_id:'a'})).toContain('格式')
    expect(scrapeBlocker({video_id:videoID})).toBe('')
    expect(scrapeBlocker({...form, video_id: videoID.toUpperCase().replaceAll('-', '')}, edit, {})).toBe('')
    expect(scrapeBlocker(form,edit,null)).toContain('候选')
    expect(scrapeBlocker({...form,video_id:''},edit,{})).toContain('视频 ID')
    expect(scrapeBlocker(form,{...edit,video_id:'b'},{})).toContain('重新查询')
    expect(scrapeBlocker(form,{...edit,tmdb_id:0},{})).toContain('TMDB')
    expect(scrapeBlocker({...form,type:'av'},edit,{})).toContain('AVID')
    expect(scrapeBlocker(form,edit,{})).toBe('')
  })
  it('弃用服务不进入主要导航及命令搜索', () => {
    expect(adminShellNavItems.some(item => item.path === '/telegram')).toBe(false)
    expect(searchMenuItems('telegram')).toEqual([])
  })
})
