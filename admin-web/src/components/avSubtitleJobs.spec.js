import { describe, expect, it } from 'vitest'
import { activeJob, jobLabel, managedSubtitle, selectedAVs, submissionSummary } from './avSubtitleJobs'

describe('AV 字幕生成', () => {
  it('混选按视频类型过滤，保留顺序，由服务端判断原片和字幕', () => {
    const rows = ['movie', 'short', 'av', 'episode', 'av'].map((type, i) => ({ id: String(i), type }))
    expect(selectedAVs(rows)).toEqual([rows[2], rows[4]])
  })

  it('只允许带后台生成凭据的中文轨重新生成', () => {
    const ai = {
      language_code: 'zh-CN', source_type: 'uploaded', status: 'ready', format: 'srt',
      label: '简体中文 · AI', metadata: { ai_job: 'f48c84bd-e2d6-43ce-a2da-b1b95dd375e8', sha256: 'a'.repeat(64) }
    }
    expect(managedSubtitle([{ ...ai, metadata: {} }, { ...ai, source_type: 'embedded' }])).toBeUndefined()
    expect(managedSubtitle([{ ...ai, metadata: null }, ai])).toBe(ai)
  })

  it('显示排队、运行阶段与取消状态', () => {
    expect(activeJob({ state: 'cancelling' })).toBe(true)
    for (const state of ['completed', 'failed', 'cancelled']) expect(activeJob({ state })).toBe(false)
    expect(jobLabel({ state: 'running', stage: 'cohere' })).toBe('补充识别')
    expect(jobLabel({ state: 'queued' })).toBe('排队中')
    expect(jobLabel({ state: 'running', stage: 'translate' })).toBe('翻译中文')
  })

  it('批量结果按原因汇总', () => {
    const message = submissionSummary([{ job_id: '1' }, { skipped: '已有字幕' }, { skipped: '已有字幕' }])
    expect(message).toBe('已提交 1 部，2 部跳过（已有字幕）')
  })
})
