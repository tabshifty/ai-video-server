import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'
import CloudDownloadList from './CloudDownloadList.vue'

const source = readFileSync(new URL('./CloudDownloadList.vue', import.meta.url), 'utf8')
const script = source.match(/<script setup>[\s\S]*?<\/script>/)?.[0] || ''
const template = source.match(/<template>[\s\S]*<\/template>/)?.[0] || ''
const style = source.match(/<style scoped>[\s\S]*?<\/style>/)?.[0] || ''

describe('115 云下载列表页', () => {
  it('通过真实 SFC 编译并复用管理端接口', () => {
    expect(CloudDownloadList).toBeTruthy()
    expect(script).toContain("import AdminTablePagination from '../components/AdminTablePagination.vue'")
    expect(script).toContain("import Layout from '../components/Layout.vue'")
    expect(script).toContain("import CloudDownloadImportDialog from '../components/CloudDownloadImportDialog.vue'")
    expect(script).toContain('listCloudDownloads')
    expect(script).toContain('retryCloudDownload')
    expect(script).toContain('previewCloudDownloadImport')
    expect(script).toContain('getCloudBrowserState')
    expect(script).toContain('getCloudLoginQR')
    expect(script).toContain('extractApiErrorMessage')
    expect(script).toContain('deleteCloudDownloadCloudFile')
    expect(script).toContain('cloudFileDeletionMeta')
    expect(script).toContain('canDeleteCloudDownloadFile')
    expect(script).toContain('hasActiveCloudFileDeletions')
  })

  it('失败和需处理任务仍然可以重试下载', () => {
    expect(template).toContain("resolveCloudImportAction(row) === 'retry-download'")
    expect(template).toContain('@click="recover(row)"')
    expect(source).toContain('return retryTask(row)')
    expect(script).toContain('retryCloudDownload(row.id)')
  })

  it('完成任务按类型在当前列表打开压缩包或视频弹窗', () => {
    expect(script).toContain('previewCloudDownloadImport(row.id)')
    expect(script).toContain("preview.kind !== 'video' && preview.kind !== 'archive'")
    expect(script).toContain('importDialogVisible.value = true')
    expect(script).not.toContain('cloudArchiveImportPath')
    expect(script).toContain('openArchiveImport(row, preview)')
    expect(template).toContain('<CloudArchiveImport')
    expect(template).toContain('@closed="closeArchiveImport"')
    expect(template).toContain('@click="openArchiveImport(row)">继续导入')
    expect(script).toContain("row.import?.kind === 'archive'")
    expect(template).toContain('入媒体库')
    expect(template).toContain(':loading="previewingImportId === row.id"')
    expect(template).toContain('<CloudDownloadImportDialog')
    expect(template).toContain(':task="importTask"')
    expect(template).toContain(':preview="importPreview"')
    expect(template).toContain('@submitted="handleImportSubmitted"')
    expect(script).toContain('importTask.value.import = importInfo')
  })

  it('按 import 状态展示导入中、已导入、已存在和重试导入', () => {
    expect(template).toContain('导入中')
    expect(template).toContain('已导入')
    expect(template).toContain('已存在')
    expect(template).toContain('重试导入')
    expect(template).toContain("resolveCloudImportAction(row) === 'importing'")
    expect(template).toContain("resolveCloudImportAction(row) === 'imported'")
    expect(template).toContain("resolveCloudImportAction(row) === 'existing'")
    expect(template).toContain("resolveCloudImportAction(row) === 'retry-import'")
    expect(template).toContain('row.import?.error_message')
    expect(template).toContain('<el-button v-else size="small" disabled>导入中</el-button>')
    expect(template).toContain('继续导入')
  })

  it('失败导入通过同一 preview + 弹窗流程重试，而不是无请求体重试', () => {
    const retryImportBlock = template.match(
      /v-else-if="resolveCloudImportAction\(row\) === 'retry-import'"[\s\S]*?<\/template>/
    )?.[0] || ''

    expect(retryImportBlock).toContain('startImport(row)')
    expect(retryImportBlock).toContain('重试导入')
    expect(retryImportBlock).not.toContain('importCloudDownload')
    expect(script).toContain('existingKind !== preview.kind')
  })

  it('活动导入期间继续轮询，并支持跳转到入库结果', () => {
    expect(script).toContain('hasActiveImportTasks')
    expect(script).toContain('hasActiveImport')
    expect(script).toContain('shouldPoll')
    expect(script).toContain('hasActiveTasks.value || hasActiveImport.value')
    expect(script).toContain('导入中，每 5 秒自动刷新')
    expect(script).toContain('importDestination')
    expect(script).toContain('router.push(destination)')
    expect(script).toMatch(/handleImportSubmitted[\s\S]*syncPolling\(\)[\s\S]*await load\(\)/)
  })

  it('已完成任务可单独确认重新下载，不走删除 115 任务接口', () => {
    expect(template).toContain('v-if="canRedownloadCloudFile(row)" command="redownload"')
    expect(template).toContain('重新下载到本地')
    const action = script.slice(script.indexOf('async function redownloadTask'), script.indexOf('async function forceRetryTask'))
    expect(action).toContain('ElMessageBox.confirm')
    expect(action).toContain('await redownloadCloudFile(row.id)')
    expect(action).not.toContain('forceRetryCloudDownload')
    expect(action).toContain('await load()')
  })

  it('已删除批次直接开放重导，保留批次可从更多菜单发起恢复', () => {
    expect(template).toContain("resolveCloudImportAction(row) === 'reimport-archive'")
    expect(template).toContain('command="reimport-archive"')
    expect(script).toContain('openArchiveImport(row, null, row.import.archive_batch_id)')
  })

  it('失败任务可通过更多菜单删除 115 任务并重新提交', () => {
    expect(template).toContain('删除 115 任务并重新提交')
    expect(template).toContain("command=\"force-retry\"")
    expect(script).toContain('forceRetryCloudDownload(row.id)')
    expect(script).toContain('canForceRetry(row)')
    expect(script).toMatch(/row\.status === 'failed' \|\| row\.status === 'blocked'/)
  })

  it('已完成任务通过更多菜单删除本地暂存文件', () => {
    expect(template).toContain('canDeleteLocalFileRow(row)')
    expect(template).toContain('删除本地文件')
    expect(template).toContain('deleteLocalFileDialogVisible')
    expect(template).toContain('localFileDeletionSizeLabel(deleteLocalFilePreview)')
    expect(script).toContain('deleteCloudDownloadLocalFile(task.id)')
    expect(template).toContain('canConfirmLocalFileDeletion(deleteLocalFilePreview)')
    expect(template).toContain('查看批次')
    expect(script).toMatch(/confirmDeleteLocalFile[\s\S]*extractErrorMessage\(error/)
  })

  it('已完成任务通过更多菜单移入 115 回收站并显式确认', () => {
    expect(template).toContain('canDeleteCloudFileRow(row)')
    expect(script).toContain('MoreFilled')
    expect(template).toContain('aria-label="更多云下载操作"')
    expect(template).toContain('v-if="canDeleteCloudFileRow(row)" command="delete-cloud-file"')
    expect(template).not.toContain("v-if=\"row.status === 'completed' || canDeleteCloudFileRow(row) || canDeleteLocalFileRow(row)\"")
    expect(template).toContain('cloudFileDeletionActionLabel(row)')
    expect(template).toContain('handleCloudFileDeletionCommand')
    expect(template).toContain('移入 115 回收站')
    expect(template).toContain('deleteCloudFileDialogVisible')
    expect(template).toContain('deleteCloudFileError')
    expect(template).toContain(':title="deleteCloudFileWarning"')
    expect(script).toContain('仅影响 115 云盘源文件')
    expect(script).toContain('不会删除本地文件或导入记录')
    expect(script).toContain('deleteCloudDownloadCloudFile(task.id)')
    expect(script).toContain('deleteCloudFileDialogVisible.value = true')
    expect(script).toContain('deleteCloudFileError.value = message')
    expect(script).toMatch(/confirmDeleteCloudFile[\s\S]*extractErrorMessage\(error/)
    expect(template).toContain(':close-on-click-modal="!deletingCloudFileId"')
    expect(template).toContain(':close-on-press-escape="!deletingCloudFileId"')
    expect(script).toContain('blockedCloudFileDeletionIds')
  })

  it('展示清理状态并在失败时提供重试，清理中继续轮询', () => {
    expect(template).toContain('cloudFileDeletionMeta(row)?.detail')
    expect(template).toContain("row.file_deletion?.status === 'deleting'")
    expect(template).toContain('移入中')
    expect(script).toContain('hasActiveCloudFileDeletions')
    expect(script).toContain('hasActiveFileDeletion.value')
    expect(script).toContain('云盘清理中，每 5 秒自动刷新')
  })

  it('状态列使用间隔一致且可换行的 Tag 展示多个状态', () => {
    expect(template).toContain('<el-tag v-if="row.blocked_reason" size="small" effect="plain" type="danger">')
    expect(style).toMatch(/\.cloud-status-cell\s*\{[^}]*display:\s*flex;[^}]*flex-wrap:\s*wrap;[^}]*gap:\s*var\(--space-2\);/)
  })

  it('操作列加宽，窄屏导入与下载按钮保持 44px 触控目标', () => {
    expect(template).toContain(':width="compactTable ? undefined : 210"')
    expect(template).toContain(":fixed=\"compactTable ? false : 'right'\"")
    expect(template).toContain('v-if="compactTable" class="compact-file"')
    expect(style).toContain('.cloud-actions')
    expect(style).toMatch(/\.cloud-actions\s*\{[^}]*flex-wrap:\s*nowrap/)
    expect(style).toMatch(/\.cloud-actions > \*\s*\{[^}]*flex:\s*0 0 auto/)
    expect(style).toMatch(/@media \(max-width: 63\.9375rem\)[\s\S]*\.cloud-actions :deep\(\.el-button\) \{\s*min-width: 44px;\s*min-height: 44px;\s*\}/)
  })

  it('不新增论坛操作列', () => {
    expect([...template.matchAll(/:label="compactTable \? '文件与操作' : '操作'"/g)]).toHaveLength(1)
    expect(template).not.toContain('发送到115')
  })

  it('展开行展示失败原因、落地路径与触发信息', () => {
    expect(template).toContain('row.error_message')
    expect(template).toContain('row.local_path')
    expect(template).toContain('row.pick_code')
    expect(template).toContain('row.retry_count')
  })

  it('保留自动刷新、二维码倒计时和响应式布局', () => {
    expect(script).toContain('POLL_INTERVAL_MS')
    expect(script).toContain('syncPolling')
    expect(script).toContain('startQrCountdown')
    expect(style).toContain('@media (max-width: 63.9375rem)')
    expect(style).toContain('.cloud-detail__path')
  })

  it('按 source 显示工具箱、手动或原帖来源', () => {
    expect(template).toContain('label="来源"')
    expect(template).toContain("row.source === 'toolbox'")
    expect(template).toContain("row.source === 'manual'")
    expect(template).toContain("row.post_title || '原帖已删除'")
  })

  it('支持入库批筛选、入库状态列与强制标记', () => {
    expect(template).toContain('aria-label="入库批筛选"')
    expect(script).toContain('ingest_batch_id')
    expect(template).toContain('label="入库状态"')
    expect(template).toContain('ingestMeta(row)')
    expect(template).toContain('row.ingest_forced')
    // 列表页必须真的 import 派生函数：漏了会在非空列表上运行期崩。
    expect(script).toContain("from './ed2kIngest.helpers'")
    expect(script).toContain('resolveIngestStatusMeta')
    expect(script).toContain('ingestBatchSelectedLabel')
  })

  it('allows selecting completed rows and batches their 115 recycle-bin move', () => {
    expect(script).toContain("import BulkActionBar from '../components/base/BulkActionBar.vue'")
    expect(script).toContain('deleteCloudDownloadCloudFiles')
    expect(script).toContain('selectedCloudFileRows')
    expect(script).toContain('cloudFileBulkActions')
    expect(script).toContain('confirmBatchDeleteCloudFiles')
    expect(script).toContain('deleteCloudDownloadCloudFiles(rows.map((row) => row.id))')
    expect(template).toContain('ref="cloudTableRef"')
    expect(template).toContain('row-key="id"')
    expect(template).toContain('type="selection"')
    expect(template).toContain(':selectable="canSelectCloudFileRow"')
    expect(template).toContain('@selection-change="onCloudFileSelectionChange"')
    expect(template).toContain('<BulkActionBar :count="selectedCloudFileRows.length" :actions="cloudFileBulkActions" />')
    expect(template).toContain('batchDeleteCloudFileDialogVisible')
    expect(template).toContain('cloud-file-delete__batch-list')
    expect(template).toContain('@click="confirmBatchDeleteCloudFiles"')
  })

  it('刷新后按最新播放关联重算选择，单条确认也需重新校验', () => {
    expect(template).toContain('v-if="row.cloud_playback_linked"')
    expect(template).toContain('已关联云盘播放')
    expect(script).toMatch(/list\.value = Array\.isArray\(data\?\.items\)[\s\S]*applyCloudFileSelectionByIDs\(selectedCloudFileIDs\(\)\)/)
    expect(script).toContain('if (!canDeleteCloudFileRow(task) || deletingCloudFileId.value) return')
  })

  it('勾选支持 Shift 区间选择，且只覆盖当前页可勾选行', () => {
    expect(script).toContain("from './cloudDownloadSelection.helpers'")
    expect(script).toContain('resolveCloudShiftRangeSelection')
    expect(script).toContain('shiftKeyPressed')
    expect(script).toContain('selectionAnchorID')
    expect(script).toContain('function onCloudFileRowSelect(selection, row)')
    expect(script).toContain('function onCloudFileSelectAll(selection)')
    expect(script).toContain("window.addEventListener('keydown', updateShiftKeyState)")
    expect(script).toContain("window.addEventListener('keyup', updateShiftKeyState)")
    expect(script).toContain("window.addEventListener('blur', updateShiftKeyFromBlur)")
    expect(script).toContain("window.removeEventListener('keydown', updateShiftKeyState)")
    expect(script).toContain("window.removeEventListener('keyup', updateShiftKeyState)")
    expect(script).toContain("window.removeEventListener('blur', updateShiftKeyFromBlur)")
    expect(script).toContain('isSelectable: canSelectCloudFileRow')
    expect(template).toContain('@select="onCloudFileRowSelect"')
    expect(template).toContain('@select-all="onCloudFileSelectAll"')
  })

  it('归档单独选择，切换后清空旧勾选，已归档列表可还原', () => {
    expect(template).toContain('已归档')
    expect(template).toContain('批量归档')
    expect(template).toContain('command="archive"')
    expect(script).toContain('archived: query.archived')
    expect(script).toContain('archiveSelection.value ? Boolean(row?.id) : canDeleteCloudFileRow(row)')
    expect(script).toContain('批量取消归档')
    expect(script).toMatch(/function toggleBatchArchive\(\) \{\s*clearCloudFileSelection\(\)/)
    expect(script).toMatch(/function confirmBatchDeleteCloudFiles\(\) \{\s*if \(archiveSelection.value\) return/)
    expect(script).toContain('setCloudDownloadsArchived(rows.map((row) => row.id), archived)')
  })

})
