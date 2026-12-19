import { describe, expect, it } from 'vitest'
import { categoryForFile, categoryHint } from './fc2Category'
import { buildEd2kIngestPayload } from './ed2kIngest.helpers'

describe('FC2 地区推荐', () => {
  it.each(['FC2-PPV-123456', 'FC2-123456', 'fc2ppv-123456', 'FC2PPV123456',
    'fc2_ppv_123456', 'FC2 123456', '[FC2-123456] 1080p', 'FC2-123456_FC2PPV123456'])(
    '识别明确的文件名 %s', name => {
      expect(categoryForFile('auto', name + '.mp4')).toBe('fc2')
    })
  it.each(['123456', 'ABC-123456', 'fc2', 'FC2-PPV-1234', 'FC2-000000', 'FC2-12345a', 'FC2-123456_ABC-123',
    'FC2-123456_FC2-789012', '/FC2-123456/film.mp4', 'prefixFC2-123456'])(
    '不从纯数字、多个番号或目录误判 %s', name => {
      expect(categoryForFile('auto', name)).toBe('japanese')
    })
  it('保留明确选择，逐片处理混合上传，统一地区的批量入库给出说明', () => {
    const names = ['FC2-123456', 'ABC-123']
    expect(names.map(name => categoryForFile('auto', name))).toEqual(['fc2', 'japanese'])
    for (const manual of ['western', 'japanese', 'fc2']) {
      expect(categoryForFile(manual, names[0])).toBe(manual)
    }
    expect(categoryHint(names, false)).toContain('1 个')
    expect(categoryHint(names, true)).toContain('分批')
    expect(categoryHint([], true)).toBe('')
  })
  it('按本批实际选中文件判定，不将自动模式提交给后端', () => {
    const payload = (names, siteCategory = 'auto') => buildEd2kIngestPayload({
      form: { videoType: 'av', siteCategory, titleMode: 'uniform', uniformTitle: 'ABC-001' },
      links: names.map(label => ({ label }))
    }).site_category
    expect(payload(['FC2-123456', 'FC2-234567'])).toBe('fc2')
    expect(payload(['FC2-123456', 'ABC-123'])).toBe('japanese')
    expect(payload(['FC2-123456'], 'western')).toBe('western')
    expect(payload(['FC2-123456'], 'japanese')).toBe('japanese')
    expect(payload([])).toBe('japanese')
  })
})
