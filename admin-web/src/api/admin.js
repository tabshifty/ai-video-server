import request from './request'

export const getUploadLimits = () => request.get('/admin/upload/limits')
export const getAdminStats = () => request.get('/admin/stats')
export const getAdminVideos = (params, signal) => request.get('/admin/videos', { params, signal })
export const getAdminPendingDeleteShorts = (params) => request.get('/admin/short-videos/pending-delete', { params })
export const getAdminVideoTags = (params) => request.get('/admin/video-tags', { params })
export const getAdminPopularVideoTags = (params) => request.get('/admin/video-tags/popular', { params })
export const getAdminVideoDetail = (id, signal) => request.get(`/admin/videos/${id}`, { signal })
export const getAVSubtitleJobs = (videoId) => request.get('/admin/av-subtitles', { params: videoId ? { video_id: videoId } : {} })
export const enqueueAVSubtitles = (ids, replaceId) => request.post('/admin/av-subtitles', {
  video_ids: ids, ...(replaceId ? { replace_subtitle_id: replaceId } : {})
})
export const cancelAVSubtitle = (jobId) => request.post(`/admin/av-subtitles/${jobId}/cancel`)
export const getAdminVideoSubtitles = (id) => request.get(`/admin/videos/${id}/subtitles`)
export const uploadAdminVideoSubtitle = (id, formData) =>
  request.post(`/admin/videos/${id}/subtitles/upload`, formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
    timeout: 0
  })
export const rescanAdminVideoSubtitles = (id) => request.post(`/admin/videos/${id}/subtitles/scan`)
export const updateAdminVideoSubtitle = (id, subtitleId, payload) =>
  request.put(`/admin/videos/${id}/subtitles/${subtitleId}`, payload)
export const deleteAdminVideoSubtitle = (id, subtitleId) =>
  request.delete(`/admin/videos/${id}/subtitles/${subtitleId}`, {
    timeout: 0
  })
export const getAdminVideoPlayURL = (id, signal) => request.get(`/admin/videos/${id}/play-url`, { signal })
export const markAdminShortVideoPendingDelete = (id) => request.post(`/admin/videos/${id}/pending-delete`)
export const keepAdminPendingDeleteShort = (id) => request.post(`/admin/videos/${id}/pending-delete/keep`)
export const captureAdminVideoThumbnail = (id, payload) => request.post(`/admin/videos/${id}/thumbnail/capture`, payload)
export const updateAdminVideo = (id, payload) => request.put(`/admin/videos/${id}`, payload)
export const deleteAdminVideo = (id, recycle = false) =>
  request.delete(`/admin/videos/${id}`, {
    timeout: 0,
    ...(recycle === true ? { params: { recycle_cloud_file: true } } : {})
  })
export const batchUpdateAdminVideos = (payload) => request.put('/admin/videos/batch-update', payload, {
  timeout: 0
})
export const batchDeleteAdminVideos = (payload) =>
  request.post('/admin/videos/batch-delete', payload, {
    timeout: 0
  })
export const previewStorage = id => request.get(`/admin/videos/${id}/storage-optimization`)
export const optimizeStorage = (id, revision) => request.post(`/admin/videos/${id}/storage-optimization`, { revision })
export const retranscodeVideo = (id) => request.post(`/admin/videos/${id}/retranscode`)
export const getAdminIPTVPlaylist = () => request.get('/admin/iptv/playlist')
export const uploadAdminIPTVPlaylist = (formData) =>
  request.post('/admin/iptv/playlist/upload', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
    timeout: 0
  })
export const updateAdminIPTVSource = (payload) => request.put('/admin/iptv/playlist/source', payload)
export const refreshAdminIPTVPlaylist = () => request.post('/admin/iptv/playlist/refresh')
export const getAdminTVAppReleases = (params) => request.get('/admin/tv-app/releases', { params })
export const getAdminTVAppReleaseDetail = (id) => request.get(`/admin/tv-app/releases/${id}`)
export const uploadAdminTVAppAPK = (formData, clientType) =>
  request.post('/admin/tv-app/releases/upload', formData, {
    params: clientType ? { client_type: clientType } : undefined,
    headers: { 'Content-Type': 'multipart/form-data' },
    timeout: 0
  })
export const updateAdminTVAppRelease = (id, payload, clientType) =>
  request.put(`/admin/tv-app/releases/${id}`, payload, {
    params: clientType ? { client_type: clientType } : undefined
  })
export const publishAdminTVAppRelease = (id, payload, clientType) =>
  request.post(`/admin/tv-app/releases/${id}/publish`, payload, {
    params: clientType ? { client_type: clientType } : undefined
  })
export const offlineAdminTVAppRelease = (id, clientType) =>
  request.post(`/admin/tv-app/releases/${id}/offline`, null, {
    params: clientType ? { client_type: clientType } : undefined
  })
export const restoreAdminTVAppRelease = (id, clientType) =>
  request.post(`/admin/tv-app/releases/${id}/restore`, null, {
    params: clientType ? { client_type: clientType } : undefined
  })
export const deleteAdminTVAppReleaseDraft = (id, clientType) =>
  request.delete(`/admin/tv-app/releases/${id}`, {
    params: clientType ? { client_type: clientType } : undefined,
    timeout: 0
  })
export const downloadAdminTVAppAPK = (id, abi, clientType) =>
  request.get(`/admin/tv-app/releases/${id}/download/${abi}`, {
    params: { client_type: clientType }, responseType: 'blob', timeout: 0
  })

export const getAdminUsers = (params) => request.get('/admin/users', { params })
export const createAdminUser = (payload) => request.post('/admin/users', payload)
export const registerAdminUser = createAdminUser
export const updateUserRole = (id, payload) => request.put(`/admin/users/${id}/role`, payload)
export const getAdminActors = (params) => request.get('/admin/actors', { params })
export const createAdminActor = (payload) => request.post('/admin/actors', payload)
export const scrapeAdminActorPreview = (payload) => request.post('/admin/actors/scrape/preview', payload)
export const updateAdminActor = (id, payload) => request.put(`/admin/actors/${id}`, payload)
export const getAdminCollections = (params) => request.get('/admin/collections', { params })
function emptyCollectionCleanupPath(kind) {
  if (kind === 'video') return '/admin/collections/cleanup-empty'
  if (kind === 'image') return '/admin/image-collections/cleanup-empty'
  throw new Error('未知合集类型')
}
export const previewAdminEmptyCollections = (kind) => request.post(`${emptyCollectionCleanupPath(kind)}/preview`)
export const cleanupAdminEmptyCollections = (kind, previewToken) =>
  request.post(emptyCollectionCleanupPath(kind), { preview_token: previewToken })
export const createAdminCollection = (payload) => request.post('/admin/collections', payload)
export const updateAdminCollection = (id, payload) => request.put(`/admin/collections/${id}`, payload)
export const deleteAdminCollection = (id) =>
  request.delete(`/admin/collections/${id}`, {
    timeout: 0
  })
export const uploadAdminImages = (formData) =>
  request.post('/admin/images/upload', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
    timeout: 0
  })
export const checkAdminImageUpload = (payload) => request.post('/admin/images/check', payload)
export const getAdminImages = (params) => request.get('/admin/images', { params })
export const getAdminImageDetail = (id) => request.get(`/admin/images/${id}`)
export const updateAdminImage = (id, payload) => request.put(`/admin/images/${id}`, payload)
export const deleteAdminImage = (id) =>
  request.delete(`/admin/images/${id}`, {
    timeout: 0
  })
export const getAdminImageViewBlob = (id, params) =>
  request.get(`/admin/images/${id}/view`, {
    params,
    responseType: 'blob'
  })
export const getAdminImageCollections = (params) => request.get('/admin/image-collections', { params })
export const createAdminImageCollection = (payload) => request.post('/admin/image-collections', payload)
export const updateAdminImageCollection = (id, payload) => request.put(`/admin/image-collections/${id}`, payload)
export const deleteAdminImageCollection = (id) =>
  request.delete(`/admin/image-collections/${id}`, {
    timeout: 0
  })
export const getAdminArchiveImportBatches = (params) => request.get('/admin/archive-import/batches', { params })
export const uploadAdminArchiveImport = (formData) =>
  request.post('/admin/archive-import/upload', formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
    timeout: 0
  })
export const getAdminArchiveImportBatchDetail = (id) => request.get(`/admin/archive-import/batches/${id}`)
export const createAdminArchiveImportGroup = (batchId, payload) =>
  request.post(`/admin/archive-import/batches/${batchId}/groups`, payload)
export const updateAdminArchiveImportGroup = (id, payload) => request.put(`/admin/archive-import/groups/${id}`, payload)
export const deleteAdminArchiveImportGroup = (id) =>
  request.delete(`/admin/archive-import/groups/${id}`, {
    timeout: 0
  })
export const assignAdminArchiveImportGroupFiles = (id, payload) =>
  request.post(`/admin/archive-import/groups/${id}/files`, payload)
export const removeAdminArchiveImportGroupFiles = (batchId, payload) =>
  request.post(`/admin/archive-import/batches/${batchId}/groups/remove-files`, payload)
export const processAdminArchiveImportGroup = (id) =>
  request.post(`/admin/archive-import/groups/${id}/process`, null, {
    timeout: 0
  })
export const deleteAdminArchiveImportBatch = (id) =>
  request.delete(`/admin/archive-import/batches/${id}`, {
    timeout: 0
  })
export const getAdminArchiveImportFileDetail = (id) => request.get(`/admin/archive-import/files/${id}`)
export const getAdminArchiveImportFileImages = (id) => request.get(`/admin/archive-import/files/${id}/images`)
export const updateAdminArchiveImportFile = (id, payload) => request.put(`/admin/archive-import/files/${id}`, payload)
export const updateAdminArchiveImportFileImages = (id, payload) => request.put(`/admin/archive-import/files/${id}/images`, payload)
export const batchUpdateAdminArchiveImportFiles = (payload) =>
  request.put('/admin/archive-import/files/batch-update', payload)
export const processAdminArchiveImportFile = (id) =>
  request.post(`/admin/archive-import/files/${id}/process`, null, {
    timeout: 0
  })
export const processAdminArchiveImportBatch = (id) =>
  request.post(`/admin/archive-import/batches/${id}/process`, null, {
    timeout: 0
  })
export const getAdminArchiveProgress = (id, since, options = {}) =>
  request.get(`/admin/archive-import/batches/${id}/progress`, { ...options, params: { since } })
export const cancelAdminArchiveExtract = (id, attempt) =>
  request.post(`/admin/archive-import/batches/${id}/cancel-extract`, { attempt })
export const retryAdminArchiveImportExtract = (id, payload) =>
  request.post(`/admin/archive-import/batches/${id}/retry-extract`, payload, {
    timeout: 0
  })
export const expandAdminArchiveImportNestedArchives = (id, payload) =>
  request.post(`/admin/archive-import/batches/${id}/expand-nested`, payload, {
    timeout: 0
  })
export const getAdminImageGenerationStatus = () => request.get('/admin/image-generation/status')
export const generateAdminImage = (payload) =>
  request.post('/admin/image-generation/generate', payload, {
    timeout: 0
  })

export const retryAdminTask = (id, videoID) =>
  request.post(`/admin/tasks/${id}/retry`, { video_id: videoID })
export const getTaskOverview = () => request.get('/admin/tasks/overview')
export const getAdminTasks = (params) => request.get('/admin/tasks', { params })
export const getAdminForumPosts = (params) => request.get('/admin/forum-posts', { params })

export const getAdminTelegramStatus = () => request.get('/admin/telegram/status')
export const issueAdminTelegramConfirmation = (payload) => request.post('/admin/telegram/confirmations', payload)
export const startAdminTelegramPhoneAuthorization = (payload) => request.post('/admin/telegram/authorizations/phone', payload)
export const startAdminTelegramQRAuthorization = (payload) => request.post('/admin/telegram/authorizations/qr', payload)
export const getAdminTelegramAuthorization = (id) => request.get(`/admin/telegram/authorizations/${id}`)
export const submitAdminTelegramAuthorizationCode = (id, payload) =>
  request.post(`/admin/telegram/authorizations/${id}/code`, payload)
export const submitAdminTelegramAuthorizationPassword = (id, payload) =>
  request.post(`/admin/telegram/authorizations/${id}/password`, payload)
export const cancelAdminTelegramAuthorization = (id) => request.post(`/admin/telegram/authorizations/${id}/cancel`)
export const previewAdminTelegramSource = (payload) => request.post('/admin/telegram/sources/preview', payload)
export const confirmAdminTelegramSource = (payload) => request.post('/admin/telegram/sources/confirm', payload)
export const getAdminTelegramSources = () => request.get('/admin/telegram/sources')
export const pauseAdminTelegramSource = (id) => request.post(`/admin/telegram/sources/${id}/pause`)
export const resumeAdminTelegramSource = (id) => request.post(`/admin/telegram/sources/${id}/resume`)
export const recoverAdminTelegramSource = (id) => request.post(`/admin/telegram/sources/${id}/recover`)
export const startAdminTelegramSourceBackfill = (id) => request.post(`/admin/telegram/sources/${id}/backfill`)
export const getAdminTelegramSourceProgress = (id) => request.get(`/admin/telegram/sources/${id}/progress`)
export const getAdminTelegramAudits = (params) => request.get('/admin/telegram/audits', { params })

export const startOrphanFileScan = () => request.post('/admin/system/orphan-files/scan')
export const getLatestOrphanFileScan = () => request.get('/admin/system/orphan-files/latest')
export const deleteLatestOrphanFileScan = (revision) =>
  request.delete('/admin/system/orphan-files/latest', {
    params: { revision },
    timeout: 0
  })

export const getAdminPasswordVaultEntries = (params) => request.get('/admin/password-vault', { params })
export const createAdminPasswordVaultEntry = (payload) => request.post('/admin/password-vault', payload)
export const updateAdminPasswordVaultEntry = (id, payload) => request.put(`/admin/password-vault/${id}`, payload)
export const deleteAdminPasswordVaultEntry = (id) =>
  request.delete(`/admin/password-vault/${id}`, {
    timeout: 0
  })
export const getAdminPasswordVaultPassword = (id) => request.get(`/admin/password-vault/${id}/password`)

export const previewSystemCleanup = () => request.get('/admin/system/cleanup/preview')
export const systemCleanup = (payload) => request.post('/admin/system/cleanup', payload)
export const getSystemLogs = (params) => request.get('/admin/system/logs', { params })

export const scrapePreview = (payload) => request.post('/admin/scrape/preview', payload, { timeout: 0 })
export const scrapeConfirm = (payload) => request.put('/admin/scrape/confirm', payload)
export const scrapeSkip = (payload) => request.put('/admin/scrape/skip', payload)
export const getAVScrapeConfig = () => request.get('/admin/av-scrape/config')
export const updateAVScrapeConfig = (payload) => request.put('/admin/av-scrape/config', payload)
export const avScrapePreview = (payload) => request.post('/admin/av-scrape/preview', payload, { timeout: 105000 })
export const avScrapeConfirm = (payload) => request.put('/admin/av-scrape/confirm', payload)

export const listCloudDownloads = (params) => request.get('/admin/cloud-downloads', { params })
export const setCloudDownloadsArchived = (taskIds, archived) =>
  request.post('/admin/cloud-downloads/batch/archive', { task_ids: taskIds, archived })
export const createCloudDownload = (data) => request.post('/admin/cloud-downloads', data)
export const createCloudDownloadBatch = (links) => request.post('/admin/cloud-downloads/batch', { links })
export const cloudDownloadStatuses = (infoHashes) => request.post('/admin/cloud-downloads/status', { info_hashes: infoHashes })
// 入库批：一次显式「批量入库」创建的批级前置要求 + 逐条结果。
export const createCloudIngestBatch = (payload) =>
  request.post('/admin/cloud-downloads/ingest-batches', payload, { timeout: 0 })
export const createDriveShortIngestBatch = (payload) =>
  request.post('/admin/cloud-drive/short-ingest-batches', payload)
export const listCloudIngestBatches = (params) =>
  request.get('/admin/cloud-downloads/ingest-batches', { params })
export const retryCloudDownload = (id) => request.post(`/admin/cloud-downloads/${id}/retry`)
export const redownloadCloudFile = (id) => request.post(`/admin/cloud-downloads/${id}/redownload`)
export const forceRetryCloudDownload = (id) =>
  request.post(`/admin/cloud-downloads/${id}/retry-force`, {}, { timeout: 0 })
export const getCloudDownloadImportTask = (id) => request.get(`/admin/cloud-downloads/${id}/import`)
export const previewCloudDownloadImport = (id) => request.post(`/admin/cloud-downloads/${id}/import/preview`)
export const importCloudDownload = (id, payload) => request.post(`/admin/cloud-downloads/${id}/import`, payload)
export const deleteCloudDownloadCloudFile = (id) =>
  request.post(`/admin/cloud-downloads/${id}/cloud-file/delete`, { confirm: true }, { timeout: 120000 })
export const deleteCloudDownloadCloudFiles = (taskIds) =>
  request.post('/admin/cloud-downloads/batch/cloud-file-delete', { task_ids: taskIds, confirm: true }, { timeout: 0 })
export const getCloudDownloadLocalFile = (id) => request.get(`/admin/cloud-downloads/${id}/local-file`)
export const deleteCloudDownloadLocalFile = (id) =>
  request.post(`/admin/cloud-downloads/${id}/local-file/delete`, { confirm: true })
export const getCloudBrowserState = (automatic = false) => automatic
  ? request.get('/admin/cloud-downloads/browser', { params: { automatic: 1 } })
  : request.get('/admin/cloud-downloads/browser')
export const getCloudLoginQR = () => request.get('/admin/cloud-downloads/login-qr')

export const getAdminArchiveWorkspace = (id) => request.get(`/admin/archive-import/batches/${id}/workspace`)
export const saveAdminArchiveWorkspace = (id, payload) => request.put(`/admin/archive-import/batches/${id}/workspace`, payload)
export const previewAdminArchiveFolders = (id, payload) => request.post(`/admin/archive-import/batches/${id}/workspace/batch-preview`, payload)
export async function submitAdminArchiveWorkspace(id, payload, since) {
  const submission = request.post(`/admin/archive-import/batches/${id}/workspace/submit`, payload)
  const token = payload.submission_id
  if (!token) return submission

  // 作业在同一个事务中落库。只读核对本次选择的文件和提交编号，绝不自动重发。
  async function checkProgress() {
    try {
      const progress = await getAdminArchiveProgress(id, since, { timeout: 4000 })
      const folders = payload.batch_import?.folders
      const targets = new Set(folders ? folders.map(f => f.directory_id) : payload.direct_import.file_ids)
      const matches = progress.changes.filter(c => c.snapshot?.submission_id === token &&
        targets.has(folders ? c.snapshot.folder_id : c.file_id))
      if (matches.length) return { submission_id: token, accepted: matches.length, progress }
    } catch { /* 进度暂不可用时仍以提交回执为准 */ }
    return null
  }
  // 提交时页面暂停常规轮询。首次查不到任务时，沿用原轮询间隔等待事务提交。
  let timer, checking
  const delayedCheck = new Promise(resolve => {
    async function probe() {
      checking = checkProgress()
      const receipt = await checking
      checking = null
      if (receipt) resolve(receipt)
      else if (timer !== undefined) timer = setTimeout(probe, 4000)
    }
    timer = setTimeout(probe, 2500)
  })
  try {
    const result = await Promise.race([submission, delayedCheck])
    // 兼容尚未支持回执的旧服务端。
    if (result?.draft || (result?.submission_id === token && Number.isInteger(result.accepted))) return result
  } catch (e) {
    if (!['ECONNABORTED', 'ETIMEDOUT', 'ERR_NETWORK', 'ERR_BAD_RESPONSE'].includes(e.code) && !(e.response?.status >= 500)) throw e
  } finally {
    clearTimeout(timer)
    timer = undefined
  }
  const receipt = await (checking ?? checkProgress())
  if (receipt) return receipt
  throw new Error('暂时无法确认入库结果，请先刷新工作台核对，避免重复提交')
}
export const generateAdminArchiveWorkspaceGroups = (id, payload) => request.post(`/admin/archive-import/batches/${id}/workspace/generate-groups`, payload)
export const previewAdminArchiveOrganization = (id, version, signal, options = {}) =>
  request.post(`/admin/archive-import/batches/${id}/workspace/organize`, { ...options, version }, { signal, timeout: 55000 })

export const getVideoRotation = (id) => request.get(`/admin/videos/${id}/rotation`)
export const previewVideoRotation = (id, mode) => request.post(`/admin/videos/${id}/rotation/preview`, { mode }, { timeout: 45000 })
export const submitVideoRotation = (id, payload) => request.post(`/admin/videos/${id}/rotation`, payload, { timeout: 60000 })

export const getRotationSelection = (params) => request.get('/admin/video-rotation-selection', { params })
export const createRotationBatch = (payload) => request.post('/admin/video-rotation-batches', payload)
export const getRecentRotationBatches = () => request.get('/admin/video-rotation-batches')
export const getRotationBatch = (id, params) => request.get(`/admin/video-rotation-batches/${id}`, { params })
export const confirmRotationBatch = (id, angle) => request.post(`/admin/video-rotation-batches/${id}/confirm`, { angle })
export const discardRotationBatch = (id) => request.delete(`/admin/video-rotation-batches/${id}`)
export const stopRotationBatch = (id) => request.post(`/admin/video-rotation-batches/${id}/stop`)

export const listAdminTvSeries = () => request.get('/admin/tv/series')
export const createAdminTvSeries = payload => request.post('/admin/tv/series', payload)
export const getAdminTvSeries = id => request.get('/admin/tv/series/' + id)
export const saveAdminTvEpisode = (id, payload) => request.post('/admin/tv/series/' + id + '/episodes', payload)

export const getAdminDramas = (params) => request.get('/admin/dramas', { params })
export const createAdminDrama = (payload) => request.post('/admin/dramas', payload)
export const getAdminDrama = (id) => request.get(`/admin/dramas/${id}`)
export const updateAdminDrama = (id, payload) => request.put(`/admin/dramas/${id}`, payload)
export const deleteAdminDrama = (id) =>
  request.delete(`/admin/dramas/${id}`, {
    timeout: 0
  })
export const uploadAdminDramaCover = (id, formData) =>
  request.post(`/admin/dramas/${id}/cover`, formData, {
    headers: { 'Content-Type': 'multipart/form-data' },
    timeout: 0
  })
export const updateAdminDramaEpisode = (dramaId, videoId, payload) =>
  request.patch(`/admin/dramas/${dramaId}/episodes/${videoId}`, payload)
export const deleteAdminDramaEpisode = (dramaId, videoId) =>
  request.delete(`/admin/dramas/${dramaId}/episodes/${videoId}`, {
    timeout: 0
  })
export const compactAdminDramaEpisodes = (dramaId) => request.post(`/admin/dramas/${dramaId}/episodes/compact`)

export const createDramaImport = (taskId, payload) =>
  request.post(`/admin/cloud-downloads/${taskId}/drama-import`, payload, {
    timeout: 0
  })
export const getDramaImportByTask = (taskId) => request.get(`/admin/cloud-downloads/${taskId}/drama-import`)
export const getDramaImportBatch = (batchId) => request.get(`/admin/drama-imports/${batchId}`)
export const previewDramaImport = (taskId) => request.get(`/admin/cloud-downloads/${taskId}/drama-import/preview`)

export const cloudSubtitle = (id, action, options = {}) =>
  request.post(`/admin/videos/${id}/subtitles/cloud`, { action, ...options }, { timeout: 190000 })
