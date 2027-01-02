import { describe, expect, it } from 'vitest'
import { completedWorkspaceDirectories, workspaceContextRows, workspaceRowFiles, workspaceRelationsApplied, organizationSelection, sameOrganizationSnapshot, applyArchiveProgress, archiveExtractMetrics, descendantIDs, selectedWorkspaceFiles, importableWorkspaceFiles, resolveWorkspaceValues, summarizeWorkspaceImport, newWorkspaceID, directoryBreadcrumbs, workspaceTree, flattenWorkspaceTree, workspaceGroupStatuses } from './archiveWorkspace.helpers'

const draft = {
  directories: [{ id: 'a', parent_id: '', name: '甲' }, { id: 'b', parent_id: 'a', name: '乙' }],
  groups: [{ id: 'main', parent_id: '', name: '主分组', config: { title: '父标题', tags: ['A'], image_collection_ids: ['图集1', '图集2'] } }, { id: 'g', parent_id: 'main', name: '子组', config: { tags: [] } }],
  files: { v: { name: 'WWW.98t.LA@新名称.mp4', directory_id: 'b', group_id: 'g', config: {} }, i: { name: '图片.jpg', directory_id: 'a', group_id: 'g', config: {} } }
}
const files = [{ id: 'v', media_kind: 'video', status: 'pending' }, { id: 'i', media_kind: 'image', status: 'pending' }]
describe('压缩包全屏工作台规则', () => {
  it('补齐时匹配出的同名总图集也和主题图集分开配对', () => {
    const d = structuredClone(draft)
    d.template = { video_collection_ids: ['旅行'] }
    Object.assign(d.groups[1], { separate_collections: true, shared_images: ['图集1'] })
    const values = resolveWorkspaceValues(d, 'v', 'video')
    expect(values.shared_videos).toEqual(['旅行'])
    expect(values.shared_images).toEqual(['图集1'])
    expect(values.image_collection_ids).toEqual(['图集1', '图集2'])
  })
  it('从分开配对的组移入普通分组时需要补齐关系', () => {
    const d = structuredClone(draft)
    d.template = { video_collection_ids: ['整包'] }
    d.groups[1].config.video_collection_ids = ['整包']
    d.groups[1].separate_collections = true
    const have = { ...resolveWorkspaceValues(d, 'v', 'video'), group_relations: true }
    expect(workspaceRelationsApplied(have, have)).toBe(true)
    d.groups[1].separate_collections = false
    const want = resolveWorkspaceValues(d, 'v', 'video')
    expect(workspaceRelationsApplied(have, want)).toBe(false)
    expect(workspaceRelationsApplied({ ...want, group_relations: true }, have)).toBe(true)
  })
  it('递归选择并去重文件夹与单文件重叠选择', () => {
    expect([...descendantIDs(draft.directories, 'a')]).toEqual(['a', 'b'])
    expect(selectedWorkspaceFiles(draft, files, ['v'], ['a'])).toEqual(['v', 'i'])
  })
  it('保留逐字段继承、显式清空及多图集顺序', () => {
    expect(resolveWorkspaceValues(draft, 'v', 'video')).toMatchObject({ title: '父标题', tags: [], image_collection_ids: ['图集1', '图集2'] })
  })
  it('文件名模式使用虚拟名称并清理指定广告', () => {
    const d = structuredClone(draft); d.groups[1].config.title_mode = 'filename'
    expect(resolveWorkspaceValues(d, 'v', 'video').title).toBe('新名称')
    expect(resolveWorkspaceValues(d, 'i', 'image').title).toBe('图片')
  })
  it('单文件标题优先于文件名模式', () => {
    const d = structuredClone(draft); d.groups[1].config.title_mode = 'filename'; d.files.v.config.title = '指定标题'
    expect(resolveWorkspaceValues(d, 'v', 'video').title).toBe('指定标题')
  })
  it('排除、成功和活动文件不能重复提交', () => {
    const d = structuredClone(draft); d.files.i.excluded = true
    expect(importableWorkspaceFiles({ draft: d, files, jobs: [{ file_id: 'v', state: 'queued' }] }, ['v', 'v', 'i'])).toEqual([])
    expect(importableWorkspaceFiles({ draft, files: [{ ...files[0], status: 'ready' }], jobs: [] }, ['v'])).toEqual([])
  })
  it('预览分别提示未选视频合集和图片合集', () => {
    const data = { draft, files, effective: { v: { title: '视频' }, i: { title: '图片' } }, jobs: [] }
    expect(summarizeWorkspaceImport(data, ['v', 'i'])).toMatchObject({ videos: 1, images: 1, missingVideoCollections: 1, missingImageCollections: 1, missingVideoImageCollections: 1, emptyTitles: [] })
  })
})

it('家庭局域网 HTTP 没有 randomUUID 时仍可新建目录和分组', () => {
  const id = newWorkspaceID({ getRandomValues: (bytes) => bytes.fill(17) })
  expect(id).toMatch(/^[a-f0-9]{8}-[a-f0-9]{4}-4[a-f0-9]{3}-[89ab][a-f0-9]{3}-[a-f0-9]{12}$/)
})


describe('工作台目录路径导航', () => {
  it('根目录、嵌套路径与不存在的目录均可安全导航', () => {
    expect(directoryBreadcrumbs(draft.directories, '')).toEqual([{ id: '', name: '根目录' }])
    expect(directoryBreadcrumbs(draft.directories, 'b')).toEqual([{ id: '', name: '根目录' }, { id: 'a', name: '甲' }, { id: 'b', name: '乙' }])
    expect(directoryBreadcrumbs(draft.directories, 'missing')).toEqual([{ id: '', name: '根目录' }])
  })
  it('目录重命名及时反映在路径中，异常循环不会无限遍历', () => {
    expect(directoryBreadcrumbs([{ id: 'a', parent_id: '', name: '新名称' }], 'a')[1].name).toBe('新名称')
    expect(directoryBreadcrumbs([{ id: 'a', parent_id: 'b', name: '甲' }, { id: 'b', parent_id: 'a', name: '乙' }], 'b')).toHaveLength(3)
  })
})

const desktopDraft = () => ({
  layout_version: 2, directories: [],
  groups: [{ id: 'a', parent_id: '', name: '甲组', config: { title_mode: 'filename', title: '组标题', tags: ['甲'], video_collection_ids: ['v1'], image_collection_ids: ['i1'] } }, { id: 'b', parent_id: '', name: '乙组', config: { title_mode: 'uniform', title: '乙标题', video_collection_ids: ['v2'], image_collection_ids: [] } }],
  files: { v: { group_id: 'a', name: '新视频.mp4', config: {} }, i: { group_id: 'a', name: '图片.jpg', config: {} } }
})
describe('文件夹入库状态', () => {
  const imported = [{ ...files[0], status: 'existing' }, { ...files[1], status: 'ready' }]
  it('子目录中的复用视频和直属图片全部完成才标记父目录，忽略非媒体文件和空目录', () => {
    const d = structuredClone(draft)
    d.directories.push({ id: 'c', parent_id: 'a' }, { id: 'empty', parent_id: '' })
    d.files.txt = { directory_id: 'c' }
    const sources = [...imported, { id: 'txt', media_kind: 'other', status: 'skipped' }]
    expect(completedWorkspaceDirectories(d, sources)).toEqual(new Set(['a', 'b']))
    d.files.i.directory_id = 'c'
    expect(completedWorkspaceDirectories(d, sources)).toEqual(new Set(['a', 'b', 'c']))
  })

  it.each(['pending', 'processing', 'failed'])('已排除的 %s 媒体仍阻止本目录和祖先显示已入库', status => {
    const d = structuredClone(draft)
    d.files.v.excluded = true
    expect(completedWorkspaceDirectories(d, [{ ...imported[0], status }, imported[1]])).toEqual(new Set())
    expect(completedWorkspaceDirectories(d, [imported[0], { ...imported[1], status }])).toEqual(new Set(['b']))
  })

  it('深层目录不依赖递归调用或目录顺序', () => {
    const directories = Array.from({ length: 10000 }, (_, i) => ({ id: String(i + 1), parent_id: i ? String(i) : '' })).reverse()
    const d = { directories, files: { v: { directory_id: '10000' } } }
    expect(completedWorkspaceDirectories(d, imported).size).toBe(10000)
  })
})

describe('文件管理器右键与编辑入库', () => {
  const video = { id: 'v', rowID: 'v' }
  const folder = { id: 'a', rowID: 'dir:a', isDirectory: true }
  const config = { title_mode: 'uniform', title: '本次标题', video_collection_ids: ['新合集'] }

  it('右击未勾选行只操作该行，已勾选行保留批量菜单，编辑入库只取右击目标', () => {
    const selection = new Map([[video.rowID, video]])
    expect(workspaceContextRows(folder, selection)).toEqual([folder])
    expect([...selection.values()]).toEqual([video])
    selection.set(folder.rowID, folder)
    expect(workspaceContextRows(video, selection)).toEqual([video, folder])
    expect(workspaceRowFiles(draft, files, [video])).toEqual(['v'])
    expect(workspaceRowFiles(draft, files, [folder])).toEqual(['v', 'i'])
    expect([...selection.values()]).toEqual([video, folder])
  })

  it('临时配置不读取原组合集或其他成员，不修改草稿，保留单独设置的标题', () => {
    const d = desktopDraft()
    d.groups[0].separate_collections = true
    d.files.i.group_id = ''
    d.files.v.config.title = '单独标题'
    const before = structuredClone(d)
    const data = { draft: d, files, jobs: [] }
    expect(summarizeWorkspaceImport(data, ['v'], { ...config, title: '' })).toMatchObject({
      ids: ['v'], missingImageCollections: 0, emptyTitles: []
    })
    expect(summarizeWorkspaceImport(data, ['v', 'i'], config)).toMatchObject({
      ids: ['v', 'i'], videos: 1, images: 1, missingImageCollections: 1, emptyTitles: []
    })
    expect(summarizeWorkspaceImport(data, ['i']).ids).toEqual([])
    expect(d).toEqual(before)
  })

  it('跳过排除、不支持、活动文件和已完成的关联，只补新目标', () => {
    const d = desktopDraft()
    d.files.v.group_id = ''
    d.files.i.excluded = true
    const done = { file_id: 'v', state: 'completed', snapshot: { ...config, group_relations: true } }
    const data = { draft: d, files: [{ ...files[0], status: 'ready' }, files[1]], jobs: [done] }
    expect(summarizeWorkspaceImport(data, ['i', 'v'], config).ids).toEqual([])
    expect(summarizeWorkspaceImport(data, ['i', 'v'], { ...config, video_collection_ids: ['另一个合集'] }).ids).toEqual(['v'])
    data.jobs = [{ file_id: 'v', state: 'running' }]
    expect(summarizeWorkspaceImport(data, ['i', 'v'], config).ids).toEqual([])
    for (const status of ['processing', 'skipped']) {
      expect(summarizeWorkspaceImport({ draft: d, files: [{ ...files[0], status }], jobs: [] }, ['v'], config).ids).toEqual([])
    }
  })
})

describe('平级桌面分组', () => {
  it('单组移动采用目标配置，单文件内容覆盖保留，合集不能覆盖分组', () => {
    const d = desktopDraft(); d.files.v.config = { title: '单独标题', video_collection_ids: ['绕过组'] }
    expect(resolveWorkspaceValues(d, 'v', 'video')).toMatchObject({ title: '单独标题', video_collection_ids: ['v1'] })
    d.files.v.group_id = 'b'
    expect(resolveWorkspaceValues(d, 'v', 'video')).toMatchObject({ title: '单独标题', video_collection_ids: ['v2'], tags: [] })
    expect(resolveWorkspaceValues(d, 'i', 'image').title).toBe('图片')
  })
  it('成功媒体新增目标可补关系，完成目标不重复提交，移出后不能直接入库', () => {
    const d = desktopDraft(); const data = { draft: d, files: [{ ...files[0], status: 'ready' }], jobs: [] }
    expect(importableWorkspaceFiles(data, ['v'])).toEqual(['v'])
    data.jobs = [{ file_id: 'v', state: 'completed', snapshot: { group_id: 'a', group_relations: true, video_collection_ids: ['v1'], image_collection_ids: ['i1'] } }]
    expect(importableWorkspaceFiles(data, ['v'])).toEqual([])
    d.groups[0].config.image_collection_ids.push('i2')
    expect(importableWorkspaceFiles(data, ['v'])).toEqual(['v'])
    d.files.v.group_id = ''
    expect(importableWorkspaceFiles(data, ['v'])).toEqual([])
  })
  it('组内存在活动任务时禁止对同组其他文件重复提交', () => {
    const d = desktopDraft()
    expect(importableWorkspaceFiles({ draft: d, files, jobs: [{ file_id: 'v', state: 'running', snapshot: { group_id: 'a' } }] }, ['i'])).toEqual([])
  })
})

it('混合组只选择视频也必须补齐组内图片目标', () => {
 const d = desktopDraft(); d.groups[0].config.image_collection_ids = []
 const result = summarizeWorkspaceImport({ draft: d, files, jobs: [], effective: { v: resolveWorkspaceValues(d, 'v', 'video') } }, ['v'])
 expect(result.missingImageCollections).toBe(1)
})

describe('大批次工作台', () => {
  it('逆序深层目录按路径展示，折叠不影响递归选择', () => {
    const directories = Array.from({ length: 10000 }, (_, i) => ({
      id: String(i + 1), parent_id: i ? String(i) : '', name: String(i)
    })).reverse()
    const tree = workspaceTree(directories)
    expect(flattenWorkspaceTree(tree, new Set()).at(-1)).toMatchObject({ id: '10000', depth: 10000 })
    expect(flattenWorkspaceTree(tree, new Set(['1']))).toHaveLength(2)
    const d = { directories, files: { v: { directory_id: '10000' } } }
    expect(selectedWorkspaceFiles(d, files, [], ['1', '9999'])).toEqual(['v'])
  })

  it('批量统计保留处理中、失败、补关联和排除状态', () => {
    const d = desktopDraft()
    d.files.i.group_id = 'b'
    const data = { draft: d, files: [{ ...files[0], status: 'ready' }, files[1]], jobs: [{ file_id: 'i', state: 'failed' }] }
    const states = workspaceGroupStatuses(data)
    expect(states.get('a')).toBe('待补充关联')
    expect(states.get('b')).toBe('有失败')
    d.files.i.excluded = true
    expect(workspaceGroupStatuses(data).get('b')).toBe('空分组')
    data.jobs = [{ file_id: 'v', state: 'running', snapshot: { group_id: 'b' } }]
    expect(workspaceGroupStatuses(data).get('b')).toBe('处理中')
  })
})

describe('工作台增量进度', () => {
  const data = { version: 5, attempt: 'a', revision: 6, draft: { layout_version: 2 }, batch: { status: 'ready' }, files, jobs: [{ id: 'j', file_id: 'v', state: 'running', snapshot: { group_id: 'g' } }] }
  const progress = { version: 5, attempt: 'a', revision: 7, status: 'completed', changes: [{ id: 'j', file_id: 'v', state: 'completed', status: 'ready', linked_video_id: 'new' }] }
  it('只替换变化的行并保留任务快照和草稿', () => {
    const next = applyArchiveProgress(data, progress)
    expect(next.files[0]).toMatchObject({ id: 'v', status: 'ready', linked_video_id: 'new' })
    expect(next.files[1]).toBe(files[1])
    expect(next.jobs[0].snapshot).toBe(data.jobs[0].snapshot)
    expect(next.draft).toBe(data.draft)
    expect(next.batch.status).toBe('completed')
    expect(applyArchiveProgress(next, { ...progress, changes: [] })).toBe(next)
  })
  it('版本、解压编号或作业快照发生变化时重新拉取', () => {
    for (const patch of [{ version: 6 }, { attempt: 'b' }, { changes: [{ ...progress.changes[0], id: 'new' }] }]) {
      expect(applyArchiveProgress(data, { ...progress, ...patch })).toBeNull()
    }
  })
  it('从增量快照合并首次提交和补充入库，保留原工作台，完成后不再建议相同合集', () => {
    const d = desktopDraft()
    const before = { ...data, draft: d }
    const snapshot = { ...d.groups[0].config, submission_id: '本次提交', group_relations: true }
    const changes = [
      { ...progress.changes[0], id: '新视频任务', snapshot },
      { id: '图片任务', file_id: 'i', state: 'queued', status: 'pending', snapshot }
    ]
    const next = applyArchiveProgress(before, { ...progress, changes })
    expect(next?.draft).toBe(d)
    expect(next.jobs).toMatchObject([{ id: '新视频任务', snapshot }, { id: '图片任务', snapshot }])
    expect(next.files[0].status).toBe('ready')
    expect(summarizeWorkspaceImport(next, ['v', 'i'], snapshot).ids).toEqual([])
    expect(before.jobs.map(j => j.id)).toEqual(['j'])
  })
  it('只有总量可测才计算百分比和剩余时间', () => {
    expect(archiveExtractMetrics({ done_bytes: 1000 }, 1000).percent).toBeNull()
    const metrics = archiveExtractMetrics({ done_bytes: 10485760, total_bytes: 31457280, started_at: '2026-01-01T00:00:00Z' }, Date.parse('2026-01-01T00:00:10Z'))
    expect(metrics).toMatchObject({ percent: 33, speed: '1.0 MiB/s', remaining: '20 秒' })
  })
})

describe('智能整理预览', () => {
  const plan = {
    version: 7, revision: 13, attempt: '本轮',
    items: [
      { id: 'a', action: 'merge', groups: ['a','b','c'], videos: 2, images: 1 },
      { id: 'd', action: 'review', groups: ['d','e'], videos: 0, images: 3, advice: { action: '合并' } },
      { id: 'f', action: 'keep', groups: ['f'], videos: 1, images: 0 }
    ]
  }
  it('只提交明确勾选且规则允许的建议，模型不能放开保护', () => {
    expect(organizationSelection(plan, ['a','a','d','f','不存在'])).toEqual({ ids: ['a'], reduction: 2, files: 3 })
    expect(organizationSelection(plan, [])).toEqual({ ids: [], reduction: 0, files: 0 })
  })
  it('任何版本、进度和解压尝试变化都会阻止应用和撤销', () => {
    expect(sameOrganizationSnapshot(plan, { ...plan })).toBe(true)
    for (const change of [{version:8},{revision:14},{attempt:'其他'}]) {
      expect(sameOrganizationSnapshot(plan, {...plan,...change})).toBe(false)
    }
    expect(sameOrganizationSnapshot(null, plan)).toBe(false)
  })
})
