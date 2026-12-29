import { describe, expect, it } from 'vitest'
import { resolveWorkspaceValues } from '../views/archiveWorkspace.helpers'
import { titleReview, titleChanges, draftWithTitles, planTitleSelections, previewTitle } from './archiveTitles'

function fixture(names) {
  const groups = [
    { id: 'a', name: '春游', config: { title_mode: 'uniform', title: '湖边春游', tags: ['户外'] } },
    { id: 'b', name: '秋日', config: { title_mode: 'filename' } }
  ]
  const files = names.map((name, i) => ({
    id: String(i), media_kind: name.endsWith('.jpg') ? 'image' : 'video', entry_type: 'file', status: 'pending'
  }))
  const nodes = Object.fromEntries(names.map((name, i) => [String(i), { name, group_id: 'a', config: { description: '保留说明' } }]))
  return { draft: { layout_version: 2, groups, files: nodes }, files, jobs: [] }
}

describe('按组推荐入库标题', () => {
  it('本地兜底以入库默认标题为父级，逐层补充组名和有意义的文件名并去重', () => {
    const data = fixture(['001.mp4', '日落.mp4', '旅行合集-海边-日出.mp4', '海边 · 冲浪.mp4', 'EP03.mp4', '旅行合集海边日落.mp4'])
    data.draft.template = { title: '旅行合集' }
    Object.assign(data.draft.groups[0], { name: '海边', config: { title: '旅行合集', title_mode: 'uniform' } })
    const { rows } = titleReview(data)
    expect(rows.map(previewTitle)).toEqual(['旅行合集 · 海边', '旅行合集 · 海边 · 日落', '旅行合集 · 海边 · 日出', '旅行合集 · 海边 · 冲浪', '旅行合集', '旅行合集 · 海边日落'])
    expect(rows[4].choice).toBe('keep')
    const saved = draftWithTitles(data.draft, titleChanges(rows).changes)
    expect(resolveWorkspaceValues(saved, '1', 'video').title).toBe('旅行合集 · 海边 · 日落')
  })
  it('已有相同生效值时不额外写入文件模式', () => {
    const data = fixture(['001.mp4', 'IMG_001.jpg'])
    const groups = [
      { name: '视频', kind: 'video', title: '湖边春游', sources: [{ id: 'a' }] },
      { name: '图片', kind: 'image', title: '湖边春游', sources: [{ id: 'a' }] }
    ]
    const { rows } = titleReview(data, '', groups)
    expect(planTitleSelections(rows, groups)).toEqual([null, { uniform: '湖边春游', choices: { 1: 'uniform' } }])
  })
  it('按即将合并的组和媒体类型推荐，模型缺项用合并后的本地规律，保留原始草稿和手工标题', () => {
    const data = fixture(['EP01.mp4', '001.jpg', '湖畔01.mp4', '湖畔02.mp4', '湖畔03.mp4', '日出.mp4', '002.mp4'])
    data.draft.files[4].group_id = 'b'
    data.draft.files[5].config.title = '人工'
    const before = structuredClone(data)
    const groups = [
      { name: '夏日 · 视频', kind: 'video', title: '夏日', sources: [{ id: 'a', rules: { episode: 'prefix', number: 'prefix' } }, { id: 'b' }] },
      { name: '春游 · 图片', kind: 'image', title: '春游', sources: [{ id: 'a' }] }
    ]
    const { rows, manual } = titleReview(data, '', groups)
    expect(manual).toBe(1)
    expect(rows.map(r => r.choice)).toEqual(['prefix', 'keep', 'keep', 'keep', 'prefix', 'uniform'])
    expect(rows[0].current).toBe('湖边春游')
    expect(rows[0].modeled).toBe(true)
    expect(previewTitle(rows[0])).toBe('夏日 · EP01')
    expect(previewTitle(rows[5])).toBe('春游')
    rows[0].group.uniform = '初夏'
    rows[4].choice = 'keep'
    expect(previewTitle(rows[0])).toBe('初夏 · EP01')
    expect(planTitleSelections(rows, groups)).toEqual([
      { uniform: '初夏', choices: { 0: 'prefix' } }, { uniform: '春游', choices: { 1: 'uniform' } }
    ])
    expect(data).toEqual(before)
  })
  it('缺少有效标题策略、站点标记和未参与整理的组不会误用模型建议', () => {
    const data = fixture(['001.mp4', 'www.example.org@旅行.mp4', '室外.mp4', 'EP01.mp4', '002.mp4'])
    data.draft.files[4].group_id = 'b'
    const groups = [{ name: '新组', title: '夏日', kind: 'video', sources: [{ id: 'a', rules: { number: '编造', text: 'uniform', episode: 'prefix' } }] }]
    const { rows } = titleReview(data, '', groups)
    expect(rows.map(r => r.choice)).toEqual(['uniform', 'keep', 'filename', 'prefix'])
    rows[0].group.uniform = '春'.repeat(200)
    expect(titleChanges(rows).error).toContain('200')
    for (const row of rows) row.choice = 'keep'
    expect(planTitleSelections(rows, groups)).toEqual([null])
  })
  it.each([
    '001.mp4', '2025-03-10_14-35-22.jpg', 'IMG_0802.jpg', 'VID_20250101_150000.mp4',
    'DSC00442.jpg', '微信图片_20250614110001.jpg', '视频 (2).mp4', '未命名.mp4', 'www.98T.la@.mp4',
    'Screen_Recording_2025-01-05.mp4', 'MP4_0001.mp4', '新建视频 (1).mp4', '录像_20230212.mp4',
    '2f9835a898c443eaa0986eca818b3e7d.mp4', '778ad20a-b722-4d82-97de-a980748eef0c.jpg', '1080P.mp4'
  ])('%s 推荐统一标题', name => {
    const { rows } = titleReview(fixture([name]))
    expect(rows[0]).toMatchObject({ suggestion: 'uniform', choice: 'uniform' })
    expect(rows[0].reason).toBeTruthy()
  })
  it.each(['www.98T.la@湖边 日出.mp4', '旅行日记 第03集.mp4', 'IMG_2024_山顶日落.jpg', 'Road to the Lake.mp4', '城南旧事.上集.mp4'])('%s 保留有主题的文件标题', name => {
    expect(titleReview(fixture([name])).rows[0].suggestion).toBe('filename')
  })
  it('同组仅尾号不同的重复标题与独立主题、期数区分，跨组不混用证据', () => {
    const data = fixture(['湖边春游-001.jpg', '湖边春游-002.jpg', '湖边春游-003.jpg', '湖边春游-004.jpg', '湖边春游 第01集.mp4', '清晨步道.mp4'])
    data.draft.files[3].group_id = 'b'
    const a = titleReview(data, 'a')
    expect(a.rows.map(r => r.suggestion)).toEqual(['uniform', 'uniform', 'uniform', 'filename', 'filename'])
    expect(titleReview(data, 'b').rows[0].suggestion).toBe('filename')
  })
  it('不能只因同前缀就抹掉有意义的主题或分集编号', () => {
    const { rows } = titleReview(fixture(['登山课-01.mp4', '登山课-02.mp4', '登山课-03.mp4', 'EP03.mp4', 'X7a9.mp4']))
    expect(rows.map(r => r.suggestion)).toEqual(['review', 'review', 'review', 'review', 'review'])
    expect(titleChanges(rows).changes).toEqual([])
  })
  it('疑似站点标记、无法确定的编码先核对，超长相机编号后有主题仍能识别', () => {
    const data = fixture(['www.example.net@清晨漫步.mp4', 'aQxUvHjK.mp4', 'IMG_' + '0'.repeat(100) + '_春游.jpg'])
    expect(titleReview(data).rows.map(r => r.suggestion)).toEqual(['review', 'review', 'filename'])
  })
  it('单文件已有标题或模式优先，排除、未分组、非待入库、已有链接和作业锁定组不参与', () => {
    const data = fixture(Array.from({ length: 10 }, (_, i) => '清晨步道' + i + '.mp4'))
    const nodes = data.draft.files
    nodes[0].config.title = '手动'
    nodes[1].config.title_mode = 'filename'
    nodes[2].excluded = true
    nodes[3].group_id = ''
    data.files[4].status = 'existing'
    data.files[5].linked_video_id = 'v'
    data.files[6].media_kind = 'other'
    nodes[7].group_id = nodes[8].group_id = 'b'
    data.jobs.push({ file_id: '7', state: 'running' })
    const result = titleReview(data)
    expect(result.rows.map(r => r.id)).toEqual(['9'])
    expect(result.manual).toBe(2)
  })
  it('混合组按每个文件的真实生效规则预览，仅写差异且不改变草稿、分组和说明', () => {
    const data = fixture(['001.mp4', 'IMG_001.jpg', 'www.98T.la@林中漫步.mp4', '湖边日出.jpg'])
    const before = structuredClone(data)
    const { rows } = titleReview(data)
    const result = titleChanges(rows)
    expect(result.changes.map(c => c.id)).toEqual(['1', '2'])
    const draft = draftWithTitles(data.draft, result.changes)
    expect(data).toEqual(before)
    expect(draft.files[1].config).toEqual({ title_mode: 'uniform', description: '保留说明' })
    expect(resolveWorkspaceValues(draft, '1', 'image').title).toBe('湖边春游')
    expect(resolveWorkspaceValues(draft, '2', 'video').title).toBe('林中漫步')
    expect(draft.groups).toEqual(before.draft.groups)
    expect(titleChanges(titleReview({ ...data, draft }).rows).changes).toHaveLength(0)
  })
  it('统一标题缺失时可用组名或手动填写，只对采用统一标题的文件生效', () => {
    const data = fixture(['001.mp4', '002.jpg', '003.jpg'])
    for (const node of Object.values(data.draft.files)) node.group_id = 'b'
    const { rows } = titleReview(data)
    expect(rows[0].group.uniform).toBe('秋日')
    rows[1].choice = 'keep'
    rows[2].choice = 'filename'
    rows[0].group.uniform = '  秋日散步  '
    const result = titleChanges(rows)
    expect(result.changes).toEqual([{ id: '0', fields: { title_mode: 'uniform', title: '秋日散步' } }])
    rows[0].group.uniform = '  '
    expect(titleChanges(rows).error).toContain('统一标题')
    rows[0].group.uniform = '春'.repeat(201)
    expect(titleChanges(rows).error).toContain('200')
  })
  it('模型与本地建议生成后允许逐项改选，空文件名不可作为组合标题', () => {
    const data = fixture(['www.98T.la@.mp4', 'X7a9.mp4', 'EP01.mp4', 'EP02.mp4', 'EP03.mp4'])
    const groups = [{ name: '春游', title: '湖边春游', kind: 'video', sources: [{ id: 'a', rules: { episode: 'prefix' } }] }]
    const { rows } = titleReview(data, '', groups)
    rows[0].choice = 'filename'
    expect(titleChanges(rows).error).toContain('文件名')
    rows[0].choice = 'prefix'
    expect(titleChanges(rows).error).toContain('文件名')
    rows[0].choice = 'keep'
    rows[2].choice = 'filename'
    rows[3].choice = rows[4].choice = 'keep'
    expect(rows[2].modeled).toBe(true)
    expect(planTitleSelections(rows, groups)).toEqual([{ uniform: '', choices: { 2: 'filename' } }])
    expect(titleChanges(rows).changes).toEqual([{ id: '2', fields: { title_mode: 'filename' } }])
  })
})

describe('按预览文件归属确认标题', () => {
  it('同一原组可拆开，图文同组时逐文件显示并只提交服务端的建议选择', () => {
    const data = fixture(['甲原片.mp4', '乙原片.mp4', '01.jpg', '不参与.mp4'])
    const plan = [
      { name: '甲', title: '春游 · 甲', sources: [{ id: 'a', files: ['0', '2'] }], suggestions: { 0: '春游 · 甲 · 原片', 2: '春游 · 甲 · 图片 01' } },
      { name: '乙', title: '春游 · 乙', sources: [{ id: 'a', files: ['1'] }], suggestions: { 1: '春游 · 乙 · 原片' } }
    ]
    const { rows, skipped } = titleReview(data, '', plan)
    expect(rows.map(previewTitle)).toEqual(['春游 · 甲 · 原片', '春游 · 甲 · 图片 01', '春游 · 乙 · 原片'])
    expect(skipped).toBe(1)
    rows[0].choice = 'keep'
    expect(planTitleSelections(rows, plan)).toEqual([
      { uniform: '', choices: { 2: 'suggested' } },
      { uniform: '', choices: { 1: 'suggested' } }
    ])
  })
})
