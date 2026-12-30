import { readFileSync } from 'node:fs'
import { describe, expect, it } from 'vitest'

const tvAppManage = readFileSync(new URL('./TvAppManage.vue', import.meta.url), 'utf8')
const qrHelper = readFileSync(new URL('./tvAppManage.qr.js', import.meta.url), 'utf8')
const queryBlock = tvAppManage.match(/const query = reactive\(\{[\s\S]*?\n\}\)/)?.[0] || ''
const resetQueryBlock = tvAppManage.match(/function resetQuery\(\) \{[\s\S]*?\n\}/)?.[0] || ''
const uploadAPKBlock = tvAppManage.match(/async function uploadAPK[\s\S]*?\n}\n\nasync function saveNotes/)?.[0] || ''
const qrBlock = tvAppManage.match(/async function refreshDownloadQRCode\(\) \{[\s\S]*?\n\}/)?.[0] || ''
const loadBlock = tvAppManage.match(/async function load\(\) \{[\s\S]*?\n\}(?=\n\nfunction resetQuery)/)?.[0] || ''
const loadCatchBlock = loadBlock.match(/} catch \(error\) \{[\s\S]*?(?=\n  } finally \{)/)?.[0] || ''
const loadFinallyBlock = loadBlock.match(/} finally \{[\s\S]*?(?=\n  \}\n\})/)?.[0] || ''
const confirmActionBlock = tvAppManage.match(/async function confirmAction[\s\S]*?\n\}(?=\n\nasync function downloadAPK)/)?.[0] || ''
const template = tvAppManage.match(/<template>([\s\S]*?)<\/template>\s*\n\s*<style scoped>/)?.[1] || ''
const style = tvAppManage.match(/<style scoped>([\s\S]*?)<\/style>/)?.[1] || ''

describe('TV app package management page', () => {
  it('defaults to the full release list so uploaded draft releases are visible', () => {
    expect(queryBlock).toContain('current_published: false')
    expect(resetQueryBlock).toContain('query.current_published = false')
    expect(tvAppManage).toContain('active-text="只看家庭可见"')
    expect(tvAppManage).toContain('inactive-text="查看全部"')
    expect(tvAppManage).toContain('const filtersVisible = ref(false)')
    expect(template).toContain('v-show="filtersVisible"')
    expect(template).toContain('清空筛选')
    expect(tvAppManage).not.toContain('默认只看家庭可见')
    expect(tvAppManage).not.toContain('默认先看当前家庭可见记录')
  })

  it('returns to the first page after uploading without changing the current visibility filter', () => {
    const uploadIndex = uploadAPKBlock.indexOf('await uploadAdminTVAppAPK(formData, clientType.value)')
    const firstPageIndex = uploadAPKBlock.indexOf('query.page = 1')
    const reloadIndex = uploadAPKBlock.indexOf('await load()')

    expect(uploadIndex).toBeGreaterThanOrEqual(0)
    expect(firstPageIndex).toBeGreaterThan(uploadIndex)
    expect(reloadIndex).toBeGreaterThan(firstPageIndex)
    expect(uploadAPKBlock).not.toContain('query.current_published = false')
    expect(uploadAPKBlock).not.toContain('query.current_published = true')
  })

  it('下载二维码、上传和说明编辑按需打开，只有一个上传入口', () => {
    expect(tvAppManage).toContain('getTVAppDownloadQRCodeTitle(clientType.value)')
    expect(qrHelper).toContain('TV 下载二维码')
    expect(qrHelper).toContain('手机端下载二维码')
    expect(template).toContain('@click="openQRCode"')
    expect(template).toContain('<el-dialog v-model="qrVisible" :title="downloadQRCodeTitle"')
    expect(template).toContain(':alt="downloadQRCodeTitle"')
    expect(template).toContain('<el-dialog v-model="uploadVisible"')
    expect(template.match(/@click="uploadAPK\(false\)"/g)).toHaveLength(1)
    expect(template).toContain('草稿和已下线版本也计入')
    expect(template).toContain('自动删除')
    expect(template).toContain('<el-dialog v-model="editVisible"')
    expect(template).toContain('@click="openNotes(row)"')
    expect(template).toContain('v-model="editing.release_notes"')
    expect(template).not.toContain('v-model="row.draft')
    expect(tvAppManage).toContain('editing.value = { ...row }')
  })

  it('builds qr urls from the current origin and falls back to the dev api target when needed', () => {
    expect(qrBlock).toContain('window.location.origin')
    expect(qrBlock).toContain('import.meta.env.DEV')
    expect(qrBlock).toContain('import.meta.env.VITE_API_PROXY_TARGET')
    expect(qrBlock).toContain('buildTVAppDownloadPageURL')
    expect(tvAppManage).not.toContain('download-link-address')
    expect(tvAppManage).not.toContain('打开下载页')
  })

  it('使用紧凑工作区且不丢失安装包命令', () => {
    expect(tvAppManage).toContain('<template #header-actions>')
    expect(tvAppManage).toContain('data-density="compact"')
    expect(tvAppManage).not.toContain('<PageHeader')
    expect(tvAppManage).not.toContain('pageTitle:')
    expect(tvAppManage).not.toContain('pageSubtitle:')
    expect(tvAppManage).toContain('@click="uploadAPK(false)"')
    expect(tvAppManage).toContain("@click=\"confirmAction(row, 'publish')\"")
    expect(tvAppManage).toContain("@click=\"confirmAction(row, 'offline')\"")
    expect(tvAppManage).toContain("@click=\"confirmAction(row, 'delete')\"")
    expect(tvAppManage).toContain('下载 APK')
  })

  it('安装包页最窄顶栏动作收为保留中文名称的 44px 图标按钮', () => {
    const headerActions = template.match(/<template #header-actions>[\s\S]*?<\/template>/)?.[0] || ''
    const mobileStart = style.indexOf('@media (max-width: 30rem)')
    const mobileStyle = mobileStart >= 0 ? style.slice(mobileStart) : ''

    expect.soft(headerActions).toMatch(/class="app-package-header-action"[^>]*aria-label="刷新安装包列表"[^>]*title="刷新安装包列表"[^>]*:icon="Refresh"[^>]*:loading="loading"[^>]*@click="load"/)
    expect.soft(headerActions).toMatch(/class="app-package-header-action"[^>]*aria-label="上传 APK"[^>]*title="上传 APK"[^>]*type="primary"[^>]*:icon="UploadFilled"[^>]*:loading="uploadLoading"[^>]*@click="uploadVisible = true"/)
    expect.soft(mobileStart).toBeGreaterThanOrEqual(0)
    expect.soft(mobileStyle).toMatch(/\.app-package-header-action\s*\{[^}]*width:\s*44px;[^}]*min-width:\s*44px;[^}]*padding:\s*0;[^}]*font-size:\s*0;/s)
    expect.soft(mobileStyle).toMatch(/\.app-package-header-action\s+:deep\(\.el-icon\)\s*\{[^}]*margin-right:\s*0;[^}]*font-size:\s*var\(--el-font-size-base\);/s)
  })

  it('客户端类型分段切换只在窄屏达到 44px 目标高度', () => {
    const clientTypeSwitch = template.match(/<el-segmented\b(?=[^>]*:model-value="clientType")[^>]*\/>/)?.[0] || ''
    const mobileStart = style.indexOf('@media (max-width: 63.9375rem)')

    expect(clientTypeSwitch).not.toBe('')
    expect(clientTypeSwitch).toContain('class="client-type-switch"')
    expect(clientTypeSwitch.match(/value: 'android_(?:tv|phone)'/g)).toHaveLength(2)
    expect(mobileStart).toBeGreaterThan(-1)
    expect(style.slice(mobileStart)).toMatch(
      /\.client-type-switch\s+:deep\(\.el-segmented__item\)\s*\{[^}]*min-height:\s*44px/
    )
    expect(style.slice(0, mobileStart)).not.toMatch(/\.client-type-switch\s+:deep\(\.el-segmented__item\)/)
  })

  it('读取失败只显示行内错误并在刷新时保留已有安装包', () => {
    const alertIndex = template.indexOf('<el-alert v-if="loadError"')
    const qrIndex = template.indexOf('@click="openQRCode"')
    const uploadIndex = template.indexOf('@click="uploadVisible = true"')
    const skeletonIndex = template.indexOf('<el-skeleton v-if="initialLoading"')
    const contentIndex = template.indexOf('<template v-else-if="!loadError || hasCurrentResult">')
    const dataContent = template.slice(contentIndex)

    expect(tvAppManage).toContain("import { shouldShowCrudCollectionSkeleton } from './crudCollectionState'")
    expect(tvAppManage).toContain('const loading = ref(true)')
    expect(tvAppManage).toContain("const loadError = ref('')")
    expect(tvAppManage).toMatch(
      /const initialLoading = computed\(\(\) => shouldShowCrudCollectionSkeleton\(\{\s*loading: loading\.value,\s*rowCount: currentItems\.value\.length\s*\}\)\)/
    )
    expect(loadBlock.indexOf("loadError.value = ''")).toBeGreaterThanOrEqual(0)
    expect(loadBlock.indexOf("loadError.value = ''")).toBeLessThan(loadBlock.indexOf('try {'))
    expect(loadCatchBlock).toContain("loadError.value = extractErrorMessage(error, '加载安装包列表失败')")
    expect(loadCatchBlock).not.toContain('applyResult(')
    expect(loadCatchBlock).not.toContain('data.items')
    expect(loadCatchBlock).not.toContain('data.total_count')
    expect(loadCatchBlock).not.toContain('ElMessage.error')
    expect(alertIndex).toBeGreaterThanOrEqual(0)
    expect(qrIndex).toBeGreaterThanOrEqual(0)
    expect(qrIndex).toBeLessThan(skeletonIndex)
    expect(uploadIndex).toBeGreaterThanOrEqual(0)
    expect(uploadIndex).toBeLessThan(skeletonIndex)
    expect(skeletonIndex).toBeGreaterThan(alertIndex)
    expect(contentIndex).toBeGreaterThan(skeletonIndex)
    expect(dataContent).toContain('aria-label="安装包摘要"')
    expect(dataContent).toContain('aria-label="发布记录"')
    expect(dataContent).toContain('<EmptyState v-if="currentTotalCount === 0"')
  })

  it('只渲染当前请求身份的缓存并拒绝迟到响应改写状态', () => {
    const requestIndex = loadBlock.indexOf('const request = buildTVAppReleaseRequest({')
    const activeIndex = loadBlock.indexOf('activeRequestKey.value = request.key')
    const fetchIndex = loadBlock.indexOf('const result = await getAdminTVAppReleases(request.params)')
    const successGuardIndex = loadBlock.indexOf('if (!isCurrentTVAppReleaseRequest(token, latestRequest)) return', fetchIndex)
    const applyIndex = loadBlock.indexOf('applyResult(result)')
    const cacheIndex = loadBlock.indexOf('cachedRequestKey.value = request.key')

    expect(tvAppManage).toContain("from './tvAppManage.requestState'")
    expect(tvAppManage).toContain('let loadSequence = 0')
    expect(tvAppManage).toContain("const activeRequestKey = ref('')")
    expect(tvAppManage).toContain('const cachedRequestKey = ref(null)')
    expect(tvAppManage).toContain('const currentCollection = computed(() => selectTVAppReleaseCache({')
    expect(tvAppManage).toContain('activeRequestKey: activeRequestKey.value')
    expect(tvAppManage).toContain('cachedRequestKey: cachedRequestKey.value')
    expect(tvAppManage).toContain('const hasCurrentResult = computed(() => currentCollection.value.hasCurrentResult)')
    expect(tvAppManage).toContain('const currentItems = computed(() => currentCollection.value.items)')
    expect(tvAppManage).toContain('const currentTotalCount = computed(() => currentCollection.value.totalCount)')
    expect(template).toContain('v-for="row in currentItems"')
    expect(template).not.toContain(':data="data.items"')

    expect(requestIndex).toBeGreaterThanOrEqual(0)
    expect(activeIndex).toBeGreaterThan(requestIndex)
    expect(fetchIndex).toBeGreaterThan(activeIndex)
    expect(successGuardIndex).toBeGreaterThan(fetchIndex)
    expect(applyIndex).toBeGreaterThan(successGuardIndex)
    expect(cacheIndex).toBeGreaterThan(applyIndex)
    expect(loadCatchBlock).toContain('if (!isCurrentTVAppReleaseRequest(token, latestRequest)) return')
    expect(loadCatchBlock.indexOf('if (!isCurrentTVAppReleaseRequest(token, latestRequest)) return')).toBeLessThan(
      loadCatchBlock.indexOf("loadError.value = extractErrorMessage(error, '加载安装包列表失败')")
    )
    expect(loadFinallyBlock).toContain('if (isCurrentTVAppReleaseRequest(token, latestRequest))')
    expect(loadFinallyBlock.indexOf('if (isCurrentTVAppReleaseRequest(token, latestRequest))')).toBeLessThan(
      loadFinallyBlock.indexOf('loading.value = false')
    )
  })

  it('按当前查询总数判断真正空态并保留非零总数的分页入口', () => {
    const releaseSection = template.slice(template.indexOf('aria-label="发布记录"'))

    expect(releaseSection).toContain('<EmptyState v-if="currentTotalCount === 0"')
    expect(releaseSection).toContain('v-for="row in currentItems"')
    expect(releaseSection).toContain('currentTotalCount > query.page_size || query.page > 1')
    expect(releaseSection).toContain(':total="currentTotalCount"')
    expect(releaseSection).not.toContain('v-if="data.items.length === 0"')
    expect(releaseSection).not.toContain('v-if="!data.total_count"')
  })

  it('仅保留行内摘要，记录在窄屏重排且不需要横向滚动', () => {
    expect(template).toContain('aria-label="安装包摘要"')
    expect(template).toContain('{{ currentTotalCount }} 个版本')
    expect(template).toContain('当前页家庭可见 {{ visibleCount }}')
    expect(template).toContain('保留最新 3 版')
    expect(template).not.toContain('<el-table')
    expect(template).not.toContain('<MetricStrip')
    expect(template).toContain('@click="versionChoice = row.id"')
    expect(template).toContain('focusedVersion ? [focusedVersion] : []')
    expect(style).toMatch(/@media\(max-width:48rem\)\s*\{\s*\.release-strip\s*\{[^}]*grid-template-columns:minmax\(0,1fr\)/)
    expect(style).not.toContain('grid-area: actions')
    expect(template).toContain('row.release_notes')
    expect(template).toContain('row.missing_abis')
    expect(template).toContain('formatBytes(abi.file_size)')
  })

  it('状态有文字且四项发布命令进入更多操作菜单', () => {
    expect(tvAppManage).toContain("import StatusIndicator from '../components/base/StatusIndicator.vue'")
    expect(template).toContain('<StatusIndicator :label="statusText(row.publish_status)" :tone="statusTone(row.publish_status)" />')
    expect(template).toContain('<el-dropdown trigger="click"')
    expect(template).toContain('更多操作')
    expect(template).toContain("@click=\"confirmAction(row, 'publish')\"")
    expect(template).toContain("@click=\"confirmAction(row, 'offline')\"")
    expect(template).toContain("@click=\"confirmAction(row, 'restore')\"")
    expect(template).toContain("@click=\"confirmAction(row, 'delete')\"")
    expect(template).toContain('@click="downloadAPK(row, abi)"')
  })

  it('下载使用带认证的请求和原始文件名，手机端隐藏架构槽位', () => {
    expect(template).toContain('class="download-link"')
    expect(template).toMatch(/<el-tooltip[^>]*:content="abi.file_name"[^>]*:trigger-keys="\[\]"/)
    expect(template).toContain("clientMeta.supportsAbi ? abi.abi : '下载 APK'")
    expect(template).toContain('<el-icon aria-hidden="true"><Download /></el-icon>')
    expect(tvAppManage).toContain('await downloadAdminTVAppAPK(row.id, abi.abi, clientType.value)')
    expect(tvAppManage).toContain('link.download = abi.file_name')
    expect(tvAppManage).toContain('URL.revokeObjectURL')
    expect(tvAppManage).not.toContain('access_token')
  })

  it('长版本、说明和文件名保留完整值，缺包在列表可见', () => {
    const compactTextRule = style.match(/\.compact-text\s*\{[^}]*\}/s)?.[0] || ''
    expect(template).toContain(':aria-label="`版本名称：${row.version_name}`"')
    expect(template).toContain(':aria-label="`版本号：${row.version_code}`"')
    expect(template).toContain('v-if="row.latest_recommended"')
    expect(template).toContain(':content="abi.file_name"')
    expect(template).toContain('缺少 {{ abi }}')
    expect(template).toContain(':title="row.release_notes"')
    expect(compactTextRule).toContain('min-width: 0;')
    expect(compactTextRule).toContain('overflow: hidden;')
    expect(compactTextRule).toContain('text-overflow: ellipsis;')
    expect(compactTextRule).toContain('white-space: nowrap;')
  })

  it('危险确认取消或关闭时终止动作且不产生未处理拒绝', () => {
    const confirmIndex = confirmActionBlock.indexOf('await ElMessageBox.confirm(')
    const catchIndex = confirmActionBlock.indexOf('} catch (error) {')
    const cancelIndex = confirmActionBlock.indexOf("if (error === 'cancel' || error === 'close')")
    const actionIndex = confirmActionBlock.lastIndexOf('await runDangerAction(item, action)')

    expect(confirmIndex).toBeGreaterThanOrEqual(0)
    expect(catchIndex).toBeGreaterThan(confirmIndex)
    expect(cancelIndex).toBeGreaterThan(catchIndex)
    expect(confirmActionBlock).toContain("ElMessage.error('操作确认失败，请重试')")
    expect(actionIndex).toBeGreaterThan(cancelIndex)
  })

  it('替换上传仍是页面文件选择器的全局命令', () => {
    expect(template).toContain('@click="uploadAPK(false)">上传并建档</el-button>')
    expect(template).toContain('@click="uploadAPK(true)">替换上传</el-button>')
    expect(tvAppManage).not.toContain('uploadAPK(row')
    expect(uploadAPKBlock).toContain("if (replaceExisting) formData.append('replace_existing', 'true')")
  })
})
