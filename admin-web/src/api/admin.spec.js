import { describe, expect, it, vi, beforeEach } from 'vitest'

const { post, get, put, remove } = vi.hoisted(() => ({
  post: vi.fn(),
  get: vi.fn(),
  put: vi.fn(),
  remove: vi.fn()
}))

vi.mock('./request', () => ({
  default: {
    post,
    get,
    put,
    delete: remove
  }
}))

import {
  previewAdminEmptyCollections,
  cleanupAdminEmptyCollections,
  batchDeleteAdminVideos,
  batchUpdateAdminArchiveImportFiles,
  batchUpdateAdminVideos,
  cancelAdminTelegramAuthorization,
  confirmAdminTelegramSource,
  createCloudDownloadBatch,
  setCloudDownloadsArchived,
  deleteAdminTVAppReleaseDraft,
  downloadAdminTVAppAPK,
  deleteAdminPasswordVaultEntry,
  deleteAdminImage,
  deleteAdminVideo,
  deleteAdminVideoSubtitle,
  deleteLatestOrphanFileScan,
  getAdminArchiveImportBatches,
  getAdminArchiveImportBatchDetail,
  getAdminArchiveImportFileDetail,
  getAdminArchiveImportFileImages,
  getAdminForumPosts,
  getAdminTelegramAuthorization,
  getAdminTelegramAudits,
  getAdminTelegramSourceProgress,
  getAdminTelegramSources,
  getAdminTelegramStatus,
  getAdminPasswordVaultEntries,
  getAdminPasswordVaultPassword,
  deleteAdminArchiveImportBatch,
  deleteAdminArchiveImportGroup,
  getAdminVideoTags,
  generateAdminImage,
  createAdminArchiveImportGroup,
  getAdminImageCollections,
  getAdminImageGenerationStatus,
  getAdminImageViewBlob,
  getAdminImages,
  getAdminPendingDeleteShorts,
  getAdminTVAppReleaseDetail,
  getAdminTVAppReleases,
  getAdminVideoSubtitles,
  getLatestOrphanFileScan,
  importCloudDownload,
  deleteCloudDownloadCloudFile,
  deleteCloudDownloadCloudFiles,
  deleteCloudDownloadLocalFile,
  getCloudDownloadLocalFile,
  keepAdminPendingDeleteShort,
  markAdminShortVideoPendingDelete,
  offlineAdminTVAppRelease,
  pauseAdminTelegramSource,
  getCloudDownloadImportTask,
  previewCloudDownloadImport,
  redownloadCloudFile,
  publishAdminTVAppRelease,
  processAdminArchiveImportBatch,
  processAdminArchiveImportFile,
  processAdminArchiveImportGroup,
  submitAdminArchiveWorkspace,
  previewAdminArchiveFolders,
  rescanAdminVideoSubtitles,
  removeAdminArchiveImportGroupFiles,
  restoreAdminTVAppRelease,
  retryAdminArchiveImportExtract,
  expandAdminArchiveImportNestedArchives,
  recoverAdminTelegramSource,
  resumeAdminTelegramSource,
  scrapePreview,
  startAdminTelegramPhoneAuthorization,
  startAdminTelegramQRAuthorization,
  startOrphanFileScan,
  startAdminTelegramSourceBackfill,
  submitAdminTelegramAuthorizationCode,
  submitAdminTelegramAuthorizationPassword,
  issueAdminTelegramConfirmation,
  previewAdminTelegramSource,
  assignAdminArchiveImportGroupFiles,
  updateAdminArchiveImportGroup,
  updateAdminTVAppRelease,
  updateAdminArchiveImportFile,
  updateAdminArchiveImportFileImages,
  updateAdminPasswordVaultEntry,
  updateAdminVideoSubtitle,
  uploadAdminTVAppAPK,
  uploadAdminArchiveImport,
  createAdminPasswordVaultEntry,
  uploadAdminVideoSubtitle,
  uploadAdminImages
} from './admin'

describe('编辑入库提交确认', () => {
  const payload = { version: 7, submission_id: '本次', direct_import: { file_ids: ['v'] } }
  const job = { file_id: 'v', snapshot: { submission_id: '本次' } }
  const submit = () => submitAdminArchiveWorkspace('batch', payload, 12)
  beforeEach(() => {
    post.mockReset()
    get.mockReset()
  })

  it.each([{ submission_id: '本次', accepted: 0 }, { draft: {}, version: 7 }])('立即接收回执或旧版完整响应 %j', async result => {
    post.mockResolvedValue(result)
    expect(await submit()).toBe(result)
    expect(get).not.toHaveBeenCalled()
    expect(post).toHaveBeenCalledWith('/admin/archive-import/batches/batch/workspace/submit', payload)
  })

  it('回执迟迟未到时按原游标核对，只提交一次', async () => {
    vi.useFakeTimers()
    try {
      post.mockReturnValue(new Promise(() => {}))
      const progress = { changes: [job] }
      get.mockResolvedValue(progress)
      const pending = submit()
      await vi.advanceTimersByTimeAsync(3000)
      expect(await pending).toEqual({ submission_id: '本次', accepted: 1, progress })
      expect(get).toHaveBeenCalledWith('/admin/archive-import/batches/batch/progress', { params: { since: 12 }, timeout: 4000 })
      expect(post).toHaveBeenCalledTimes(1)
    } finally { vi.useRealTimers() }
  })

  it('响应断开时可通过已经完成的作业核对', async () => {
    post.mockRejectedValue({ code: 'ERR_NETWORK' })
    get.mockResolvedValue({ changes: [{ ...job, state: 'completed' }] })
    expect(await submit()).toMatchObject({ submission_id: '本次', accepted: 1 })
    expect(post).toHaveBeenCalledTimes(1)
  })

  it('文件夹预览只读，批量提交断线只核对同一编号和目录', async () => {
    const batch = { version: 7, batch_import: { folders: [{ directory_id: 'd' }] } }
    await previewAdminArchiveFolders('batch', batch)
    expect(post).toHaveBeenCalledWith('/admin/archive-import/batches/batch/workspace/batch-preview', batch)
    post.mockReset().mockRejectedValue({ code: 'ERR_NETWORK' })
    get.mockResolvedValue({ changes: [job, { ...job, snapshot: { ...job.snapshot, folder_id: 'other' } }, { ...job, snapshot: { ...job.snapshot, folder_id: 'd' } }] })
    await expect(submitAdminArchiveWorkspace('batch', { ...batch, submission_id: '本次' }, 12)).resolves.toMatchObject({ accepted: 1 })
    expect(post).toHaveBeenCalledTimes(1)
  })

  it('首次核对尚未提交时继续只读查询，确认后停止', async () => {
    vi.useFakeTimers()
    try {
      post.mockReturnValue(new Promise(() => {}))
      get.mockResolvedValueOnce({ changes: [] }).mockResolvedValueOnce({ changes: [job] })
      const pending = submit()
      await vi.advanceTimersByTimeAsync(12000)
      expect(await pending).toMatchObject({ submission_id: '本次', accepted: 1 })
      expect(get).toHaveBeenCalledTimes(2)
      expect(post).toHaveBeenCalledTimes(1)
    } finally { vi.useRealTimers() }
  })

  it('超时后不能把其他提交或其他文件当作本次成功', async () => {
    post.mockRejectedValue({ code: 'ECONNABORTED' })
    get.mockResolvedValue({ changes: [{ file_id: 'v', snapshot: { submission_id: '其他' } }, { ...job, file_id: 'i' }] })
    await expect(submit()).rejects.toThrow('请先刷新工作台核对')
    expect(post).toHaveBeenCalledTimes(1)
  })

  it('明确的冲突原样返回，不触发核对', async () => {
    const conflict = { code: 409, message: '草稿冲突' }
    post.mockRejectedValue(conflict)
    await expect(submit()).rejects.toBe(conflict)
    expect(get).not.toHaveBeenCalled()
  })
})

describe('空合集清理接口', () => {
  it.each([
    ['video', '/admin/collections/cleanup-empty'],
    ['image', '/admin/image-collections/cleanup-empty']
  ])('%s 先预览、仅提交签名凭据', (kind, path) => {
    previewAdminEmptyCollections(kind)
    expect(post).toHaveBeenCalledWith(`${path}/preview`)
    cleanupAdminEmptyCollections(kind, 'signed-preview')
    expect(post).toHaveBeenCalledWith(path, { preview_token: 'signed-preview' })
  })
})

describe('admin forum post api', () => {
  beforeEach(() => {
    get.mockReset()
    get.mockResolvedValue({ ok: true })
  })

  it('loads the read-only forum post list with pagination', async () => {
    await getAdminForumPosts({ page: 2, page_size: 20, q: '资源' })

    expect(get).toHaveBeenCalledWith('/admin/forum-posts', {
      params: { page: 2, page_size: 20, q: '资源' }
    })
  })
})

describe('telegram management apis', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    get.mockResolvedValue({ ok: true })
    post.mockResolvedValue({ ok: true })
  })

  it('uses the management workflow instead of a raw source create endpoint', async () => {
    const confirmation = {
      action: 'authorization_phone',
      current_password: 'admin-password',
      confirmed: true
    }
    const sourcePreview = {
      chat_ref: 'https://t.me/+private-invite',
      confirmation_ticket: 'preview-ticket'
    }
    const sourceConfirm = {
      preview_id: 'preview-1',
      chat_ref: 'https://t.me/+private-invite',
      confirmation_ticket: 'confirm-ticket'
    }

    await getAdminTelegramStatus()
    await issueAdminTelegramConfirmation(confirmation)
    await startAdminTelegramPhoneAuthorization({ confirmation_ticket: 'phone-ticket' })
    await startAdminTelegramQRAuthorization({ confirmation_ticket: 'qr-ticket' })
    await getAdminTelegramAuthorization('authorization-1')
    await submitAdminTelegramAuthorizationCode('authorization-1', { code: '12345' })
    await submitAdminTelegramAuthorizationPassword('authorization-1', { password: 'telegram-2fa' })
    await cancelAdminTelegramAuthorization('authorization-1')
    await previewAdminTelegramSource(sourcePreview)
    await confirmAdminTelegramSource(sourceConfirm)
    await getAdminTelegramSources()
    await pauseAdminTelegramSource('source-1')
    await resumeAdminTelegramSource('source-1')
    await recoverAdminTelegramSource('source-1')
    await startAdminTelegramSourceBackfill('source-1')
    await getAdminTelegramSourceProgress('source-1')
    await getAdminTelegramAudits({ page: 2, page_size: 10, action: 'source.paused' })

    expect(get).toHaveBeenCalledWith('/admin/telegram/status')
    expect(post).toHaveBeenCalledWith('/admin/telegram/confirmations', confirmation)
    expect(post).toHaveBeenCalledWith('/admin/telegram/authorizations/phone', { confirmation_ticket: 'phone-ticket' })
    expect(post).toHaveBeenCalledWith('/admin/telegram/authorizations/qr', { confirmation_ticket: 'qr-ticket' })
    expect(get).toHaveBeenCalledWith('/admin/telegram/authorizations/authorization-1')
    expect(post).toHaveBeenCalledWith('/admin/telegram/authorizations/authorization-1/code', { code: '12345' })
    expect(post).toHaveBeenCalledWith('/admin/telegram/authorizations/authorization-1/password', { password: 'telegram-2fa' })
    expect(post).toHaveBeenCalledWith('/admin/telegram/authorizations/authorization-1/cancel')
    expect(post).toHaveBeenCalledWith('/admin/telegram/sources/preview', sourcePreview)
    expect(post).toHaveBeenCalledWith('/admin/telegram/sources/confirm', sourceConfirm)
    expect(get).toHaveBeenCalledWith('/admin/telegram/sources')
    expect(post).toHaveBeenCalledWith('/admin/telegram/sources/source-1/pause')
    expect(post).toHaveBeenCalledWith('/admin/telegram/sources/source-1/resume')
    expect(post).toHaveBeenCalledWith('/admin/telegram/sources/source-1/recover')
    expect(post).toHaveBeenCalledWith('/admin/telegram/sources/source-1/backfill')
    expect(get).toHaveBeenCalledWith('/admin/telegram/sources/source-1/progress')
    expect(get).toHaveBeenCalledWith('/admin/telegram/audits', {
      params: { page: 2, page_size: 10, action: 'source.paused' }
    })
  })
})

describe('uploadAdminImages', () => {
  beforeEach(() => {
    post.mockReset()
    post.mockResolvedValue({ ok: true })
  })

  it('disables request timeout for long-running image uploads', async () => {
    const formData = new FormData()

    await uploadAdminImages(formData)

    expect(post).toHaveBeenCalledWith('/admin/images/upload', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 0
    })
  })
})

describe('image generation apis', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    get.mockResolvedValue({ ok: true })
    post.mockResolvedValue({ ok: true })
  })

  it('loads redacted image generation status and disables timeout for generation', async () => {
    const payload = { prompt: '生成海报', n: 1 }

    await getAdminImageGenerationStatus()
    await generateAdminImage(payload)

    expect(get).toHaveBeenCalledWith('/admin/image-generation/status')
    expect(post).toHaveBeenCalledWith('/admin/image-generation/generate', payload, {
      timeout: 0
    })
  })
})

describe('admin image library apis', () => {
  beforeEach(() => {
    get.mockReset()
    get.mockResolvedValue({ ok: true })
  })

  it('loads image assets, collections and view blobs for workbench references', async () => {
    await getAdminImages({ q: '封面', status: 'ready', active: 1, stored_mime: 'image/png,image/jpeg,image/webp' })
    await getAdminImageCollections({ active: 1 })
    await getAdminImageViewBlob('image-1', { w: 360, h: 270, fit: 'cover', q: 78 })

    expect(get).toHaveBeenCalledWith('/admin/images', {
      params: { q: '封面', status: 'ready', active: 1, stored_mime: 'image/png,image/jpeg,image/webp' }
    })
    expect(get).toHaveBeenCalledWith('/admin/image-collections', {
      params: { active: 1 }
    })
    expect(get).toHaveBeenCalledWith('/admin/images/image-1/view', {
      params: { w: 360, h: 270, fit: 'cover', q: 78 },
      responseType: 'blob'
    })
  })
})

describe('admin password vault apis', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    put.mockReset()
    remove.mockReset()
    get.mockResolvedValue({ ok: true })
    post.mockResolvedValue({ ok: true })
    put.mockResolvedValue({ ok: true })
    remove.mockResolvedValue({ ok: true })
  })

  it('requests password vault list and password reveal endpoints', async () => {
    await getAdminPasswordVaultEntries({ q: 'nas', page: 1 })
    await getAdminPasswordVaultPassword('entry-1')

    expect(get).toHaveBeenCalledWith('/admin/password-vault', {
      params: { q: 'nas', page: 1 }
    })
    expect(get).toHaveBeenCalledWith('/admin/password-vault/entry-1/password')
  })

  it('creates, updates and deletes password vault entries', async () => {
    const payload = { name: 'NAS', account: 'admin', password: 'secret', url: '', note: '' }

    await createAdminPasswordVaultEntry(payload)
    await updateAdminPasswordVaultEntry('entry-1', payload)
    await deleteAdminPasswordVaultEntry('entry-1')

    expect(post).toHaveBeenCalledWith('/admin/password-vault', payload)
    expect(put).toHaveBeenCalledWith('/admin/password-vault/entry-1', payload)
    expect(remove).toHaveBeenCalledWith('/admin/password-vault/entry-1', {
      timeout: 0
    })
  })
})

describe('archive import apis', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    put.mockReset()
    remove.mockReset()
    get.mockResolvedValue({ ok: true })
    post.mockResolvedValue({ ok: true })
    put.mockResolvedValue({ ok: true })
    remove.mockResolvedValue({ ok: true })
  })

  it('loads archive batches and file detail endpoints', async () => {
    await getAdminArchiveImportBatches({ page: 2, page_size: 20 })
    await getAdminArchiveImportBatchDetail('batch-1')
    await getAdminArchiveImportFileDetail('file-1')
    await getAdminArchiveImportFileImages('file-1')

    expect(get).toHaveBeenCalledWith('/admin/archive-import/batches', {
      params: { page: 2, page_size: 20 }
    })
    expect(get).toHaveBeenCalledWith('/admin/archive-import/batches/batch-1')
    expect(get).toHaveBeenCalledWith('/admin/archive-import/files/file-1')
    expect(get).toHaveBeenCalledWith('/admin/archive-import/files/file-1/images')
  })

  it('updates archive import files through the semantic batch endpoint', async () => {
    const payload = {
      targets: [{ id: 'file-1', updated_at: '2026-07-12T05:00:00Z' }],
      title_mode: 'filename'
    }

    await batchUpdateAdminArchiveImportFiles(payload)

    expect(put).toHaveBeenCalledWith('/admin/archive-import/files/batch-update', payload)
  })

  it('uploads archive imports and processes batches or files', async () => {
    const formData = new FormData()
    const payload = { password: 'secret', encoding_mode: 'auto' }

    await uploadAdminArchiveImport(formData)
    await deleteAdminArchiveImportBatch('batch-1')
    await updateAdminArchiveImportFile('file-1', { title: '标题' })
    await updateAdminArchiveImportFileImages('file-1', { image_file_ids: ['image-1'] })
    await processAdminArchiveImportFile('file-1')
    await processAdminArchiveImportBatch('batch-1')
    await retryAdminArchiveImportExtract('batch-1', payload)
    await expandAdminArchiveImportNestedArchives('batch-1', payload)

    expect(post).toHaveBeenCalledWith('/admin/archive-import/upload', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 0
    })
    expect(remove).toHaveBeenCalledWith('/admin/archive-import/batches/batch-1', {
      timeout: 0
    })
    expect(put).toHaveBeenCalledWith('/admin/archive-import/files/file-1', { title: '标题' })
    expect(put).toHaveBeenCalledWith('/admin/archive-import/files/file-1/images', { image_file_ids: ['image-1'] })
    expect(post).toHaveBeenCalledWith('/admin/archive-import/files/file-1/process', null, {
      timeout: 0
    })
    expect(post).toHaveBeenCalledWith('/admin/archive-import/batches/batch-1/process', null, {
      timeout: 0
    })
    expect(post).toHaveBeenCalledWith('/admin/archive-import/batches/batch-1/retry-extract', payload, {
      timeout: 0
    })
    expect(post).toHaveBeenCalledWith('/admin/archive-import/batches/batch-1/expand-nested', payload, {
      timeout: 0
    })
  })

  it('manages archive import groups within a batch', async () => {
    const groupPayload = {
      name: '第一组',
      note: '说明',
      file_ids: ['file-1']
    }
    const updatePayload = {
      name: '第一组',
      note: '更新说明',
      title: '组标题',
      description: '组说明',
      tags: ['tag-a'],
      video_type: 'short',
      video_collection_ids: ['collection-1'],
      image_collection_ids: ['image-collection-1']
    }
    const filePayload = { file_ids: ['file-1', 'file-2'] }

    await createAdminArchiveImportGroup('batch-1', groupPayload)
    await updateAdminArchiveImportGroup('group-1', updatePayload)
    await assignAdminArchiveImportGroupFiles('group-1', filePayload)
    await removeAdminArchiveImportGroupFiles('batch-1', filePayload)
    await processAdminArchiveImportGroup('group-1')
    await deleteAdminArchiveImportGroup('group-1')

    expect(post).toHaveBeenCalledWith('/admin/archive-import/batches/batch-1/groups', groupPayload)
    expect(put).toHaveBeenCalledWith('/admin/archive-import/groups/group-1', updatePayload)
    expect(post).toHaveBeenCalledWith('/admin/archive-import/groups/group-1/files', filePayload)
    expect(post).toHaveBeenCalledWith('/admin/archive-import/batches/batch-1/groups/remove-files', filePayload)
    expect(post).toHaveBeenCalledWith('/admin/archive-import/groups/group-1/process', null, {
      timeout: 0
    })
    expect(remove).toHaveBeenCalledWith('/admin/archive-import/groups/group-1', {
      timeout: 0
    })
  })
})

describe('scrape preview apis', () => {
  beforeEach(() => {
    post.mockReset()
    post.mockResolvedValue({ ok: true })
  })

  it('disables request timeout for external scrape preview', async () => {
    const payload = { type: 'tv', title: 'The Lead' }

    await scrapePreview(payload)

    expect(post).toHaveBeenCalledWith('/admin/scrape/preview', payload, {
      timeout: 0
    })
  })
})

describe('orphan file scan apis', () => {
  beforeEach(() => {
    post.mockReset()
    get.mockReset()
    remove.mockReset()
    post.mockResolvedValue({ ok: true })
    get.mockResolvedValue({ ok: true })
    remove.mockResolvedValue({ ok: true })
  })

  it('starts, loads and deletes orphan file scans', async () => {
    await startOrphanFileScan()
    await getLatestOrphanFileScan()
    await deleteLatestOrphanFileScan('2026-12-24T10:00:00Z')

    expect(post).toHaveBeenCalledWith('/admin/system/orphan-files/scan')
    expect(get).toHaveBeenCalledWith('/admin/system/orphan-files/latest')
    expect(remove).toHaveBeenCalledWith('/admin/system/orphan-files/latest', {
      params: { revision: '2026-12-24T10:00:00Z' },
      timeout: 0
    })
  })
})

describe('video tag apis', () => {
  beforeEach(() => {
    get.mockReset()
  })

  it('requests admin video tags with query params', async () => {
    await getAdminVideoTags({ q: '动作', limit: 12 })

    expect(get).toHaveBeenCalledWith('/admin/video-tags', {
      params: { q: '动作', limit: 12 }
    })
  })
})

describe('pending delete short video apis', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    get.mockResolvedValue({ ok: true })
    post.mockResolvedValue({ ok: true })
  })

  it('loads queue and exposes mark/keep actions', async () => {
    await getAdminPendingDeleteShorts({ page: 1, page_size: 20 })
    await markAdminShortVideoPendingDelete('video-1')
    await keepAdminPendingDeleteShort('video-1')

    expect(get).toHaveBeenCalledWith('/admin/short-videos/pending-delete', {
      params: { page: 1, page_size: 20 }
    })
    expect(post).toHaveBeenCalledWith('/admin/videos/video-1/pending-delete')
    expect(post).toHaveBeenCalledWith('/admin/videos/video-1/pending-delete/keep')
  })
})

describe('tv app release apis', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    put.mockReset()
    remove.mockReset()
  })

  it('requests tv app release list and detail', async () => {
    await getAdminTVAppReleases({ q: '84', status: 'draft', client_type: 'android_tv' })
    await getAdminTVAppReleaseDetail(12)

    expect(get).toHaveBeenCalledWith('/admin/tv-app/releases', {
      params: { q: '84', status: 'draft', client_type: 'android_tv' }
    })
    expect(get).toHaveBeenCalledWith('/admin/tv-app/releases/12')
  })

  it('uploads tv apk with multipart and timeout disabled', async () => {
    const formData = new FormData()

    await uploadAdminTVAppAPK(formData, 'android_phone')

    expect(post).toHaveBeenCalledWith('/admin/tv-app/releases/upload', formData, {
      params: { client_type: 'android_phone' },
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 0
    })
  })

  it('安装包下载使用管理员请求客户端并保留端和架构参数', async () => {
    await downloadAdminTVAppAPK(12, 'arm64-v8a', 'android_tv')
    expect(get).toHaveBeenCalledWith('/admin/tv-app/releases/12/download/arm64-v8a', {
      params: { client_type: 'android_tv' }, responseType: 'blob', timeout: 0
    })
  })

  it('updates publish lifecycle for tv app release', async () => {
    const payload = { release_notes: '修复 IPTV 闪退', remarks: '推荐升级' }

    await updateAdminTVAppRelease(12, payload, 'android_tv')
    await publishAdminTVAppRelease(12, payload, 'android_tv')
    await offlineAdminTVAppRelease(12, 'android_tv')
    await restoreAdminTVAppRelease(12, 'android_tv')
    await deleteAdminTVAppReleaseDraft(12, 'android_tv')

    expect(put).toHaveBeenCalledWith('/admin/tv-app/releases/12', payload, {
      params: { client_type: 'android_tv' }
    })
    expect(post).toHaveBeenCalledWith('/admin/tv-app/releases/12/publish', payload, {
      params: { client_type: 'android_tv' }
    })
    expect(post).toHaveBeenCalledWith('/admin/tv-app/releases/12/offline', null, {
      params: { client_type: 'android_tv' }
    })
    expect(post).toHaveBeenCalledWith('/admin/tv-app/releases/12/restore', null, {
      params: { client_type: 'android_tv' }
    })
    expect(remove).toHaveBeenCalledWith('/admin/tv-app/releases/12', {
      params: { client_type: 'android_tv' },
      timeout: 0
    })
  })
})

describe('video subtitle apis', () => {
  beforeEach(() => {
    get.mockReset()
    post.mockReset()
    put.mockReset()
    remove.mockReset()
  })

  it('requests subtitle list and rescan by video id', async () => {
    await getAdminVideoSubtitles('video-1')
    await rescanAdminVideoSubtitles('video-1')

    expect(get).toHaveBeenCalledWith('/admin/videos/video-1/subtitles')
    expect(post).toHaveBeenCalledWith('/admin/videos/video-1/subtitles/scan')
  })

  it('uploads subtitle files with multipart form data', async () => {
    const formData = new FormData()

    await uploadAdminVideoSubtitle('video-1', formData)

    expect(post).toHaveBeenCalledWith('/admin/videos/video-1/subtitles/upload', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 0
    })
  })

  it('updates and deletes subtitle records', async () => {
    const payload = { language_code: 'zh-CN', is_default: true }

    await updateAdminVideoSubtitle('video-1', 'subtitle-1', payload)
    await deleteAdminVideoSubtitle('video-1', 'subtitle-1')

    expect(put).toHaveBeenCalledWith('/admin/videos/video-1/subtitles/subtitle-1', payload)
    expect(remove).toHaveBeenCalledWith('/admin/videos/video-1/subtitles/subtitle-1', {
      timeout: 0
    })
  })
})

describe('video delete apis', () => {
  beforeEach(() => {
    post.mockReset()
    remove.mockReset()
  })

  it('requests batch delete for selected video ids', async () => {
    const payload = { video_ids: ['video-1', 'video-2'] }

    await batchDeleteAdminVideos(payload)

    expect(post).toHaveBeenCalledWith('/admin/videos/batch-delete', payload, {
      timeout: 0
    })
  })

  it('仅在明确勾选时提交云盘回收参数', async () => {
    await deleteAdminVideo('video-1', false)
    await deleteAdminVideo('video-2', true)
    expect(remove).toHaveBeenNthCalledWith(1, '/admin/videos/video-1', { timeout: 0 })
    expect(remove).toHaveBeenNthCalledWith(2, '/admin/videos/video-2', {
      timeout: 0, params: { recycle_cloud_file: true }
    })
  })

  it('disables timeout for destructive delete requests', async () => {
    await deleteAdminVideo('video-1')
    await deleteAdminImage('image-1')
    await deleteAdminVideoSubtitle('video-1', 'subtitle-1')

    expect(remove).toHaveBeenCalledWith('/admin/videos/video-1', {
      timeout: 0
    })
    expect(remove).toHaveBeenCalledWith('/admin/images/image-1', {
      timeout: 0
    })
    expect(remove).toHaveBeenCalledWith('/admin/videos/video-1/subtitles/subtitle-1', {
      timeout: 0
    })
  })
})

describe('video batch update apis', () => {
  beforeEach(() => {
    put.mockReset()
    put.mockResolvedValue({ ok: true })
  })

  it('requests batch update for selected video ids', async () => {
    const payload = {
      video_ids: ['video-1', 'video-2'],
      update_title: true,
      title: '统一标题'
    }

    await batchUpdateAdminVideos(payload)

    expect(put).toHaveBeenCalledWith('/admin/videos/batch-update', payload, {
      timeout: 0
    })
  })
})

describe('cloud download batch api', () => {
  beforeEach(() => {
    post.mockReset()
    post.mockResolvedValue({ ok: true })
  })

  it('posts the selected raw links to the batch endpoint', async () => {
    await createCloudDownloadBatch(['ed2k://a', 'ed2k://b'])

    expect(post).toHaveBeenCalledWith('/admin/cloud-downloads/batch', {
      links: ['ed2k://a', 'ed2k://b']
    })
  })

  it.each([true, false])('归档与还原通过独立接口显式设置状态 %s', async (archived) => {
    await setCloudDownloadsArchived([7, 8], archived)
    expect(post).toHaveBeenCalledWith('/admin/cloud-downloads/batch/archive', { task_ids: [7, 8], archived })
  })
})

describe('cloud download import apis', () => {
  beforeEach(() => {
    post.mockReset()
    post.mockResolvedValue({ ok: true })
  })

  it('补回本地文件使用独立接口', async () => {
    await redownloadCloudFile(42)
    expect(post).toHaveBeenCalledWith('/admin/cloud-downloads/42/redownload')
  })

  it('previews the selected cloud download task import type', async () => {
    await getCloudDownloadImportTask('9223372036854775807')
    expect(get).toHaveBeenCalledWith('/admin/cloud-downloads/9223372036854775807/import')
    await previewCloudDownloadImport(42)

    expect(post).toHaveBeenCalledWith('/admin/cloud-downloads/42/import/preview')
  })

  it('posts a video import body to the task import endpoint', async () => {
    const payload = {
      kind: 'video',
      type: 'short',
      site_category: '',
      title: '标题',
      description: '描述',
      tags: ['标签'],
      actor_ids: ['aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa'],
      actor_names: ['新演员'],
      collection_ids: ['bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb'],
      image_collection_id: 'cccccccc-cccc-4ccc-8ccc-cccccccccccc'
    }

    await importCloudDownload(42, payload)

    expect(post).toHaveBeenCalledWith('/admin/cloud-downloads/42/import', payload)
  })

  it('posts an archive import body with password fields', async () => {
    const payload = {
      kind: 'archive',
      title: '压缩包标题',
      default_description: '说明',
      default_tags: ['标签'],
      default_video_collection_ids: ['bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb'],
      default_image_collection_ids: ['cccccccc-cccc-4ccc-8ccc-cccccccccccc'],
      has_password: true,
      password: 'secret'
    }

    await importCloudDownload(42, payload)

    expect(post).toHaveBeenCalledWith('/admin/cloud-downloads/42/import', payload)
  })

  it('posts an explicit confirmation when moving the 115 source to recycle', async () => {
    await deleteCloudDownloadCloudFile(42)

    expect(post).toHaveBeenCalledWith(
      '/admin/cloud-downloads/42/cloud-file/delete',
      { confirm: true },
      { timeout: 120000 }
    )
  })

  it('posts an explicit confirmation for a batch recycle-bin move', async () => {
    await deleteCloudDownloadCloudFiles([42, 43])

    expect(post).toHaveBeenCalledWith(
      '/admin/cloud-downloads/batch/cloud-file-delete',
      { task_ids: [42, 43], confirm: true },
      { timeout: 0 }
    )
  })

  it('reads and deletes the local staging file through their own endpoints', async () => {
    await getCloudDownloadLocalFile(42)
    await deleteCloudDownloadLocalFile(42)

    expect(get).toHaveBeenCalledWith('/admin/cloud-downloads/42/local-file')
    expect(post).toHaveBeenCalledWith(
      '/admin/cloud-downloads/42/local-file/delete',
      { confirm: true }
    )
  })
})
