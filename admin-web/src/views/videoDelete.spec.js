import { afterEach, describe, expect, it, vi } from 'vitest'
import { ElCheckbox, ElMessageBox } from 'element-plus'
import { batchDeleteFeedback, confirmVideoDelete } from './videoDelete'

const cloud = { id: 'cloud', title: '云端视频', cloud_only: true }
const local = { id: 'local', title: '本地视频' }
const localized = { id: 'copy', title: '转本地视频', cloud_linked: true }

afterEach(() => vi.restoreAllMocks())

describe('视频管理删除确认', () => {
  it('纯本地或待关联视频只确认删除，不显示回收选项', async () => {
    const confirm = vi.spyOn(ElMessageBox, 'confirm').mockResolvedValue('confirm')
    expect(await confirmVideoDelete([local])).toEqual([])
    expect(confirm).toHaveBeenCalledWith(expect.stringMatching(/本地视频.*本地原片.*无法.*恢复/), '删除视频', expect.objectContaining({
      type: 'warning', confirmButtonType: 'danger', confirmButtonText: '确认删除', cancelButtonText: '取消',
      autofocus: false, closeOnClickModal: false
    }))
    expect(await confirmVideoDelete([{ ...local, status: 'cloud_pending' }])).toEqual([])
    expect(typeof confirm.mock.calls[1][0]).toBe('string')
  })

  it('每次确认默认不勾选，勾选只返回弹窗打开时已关联的项目', async () => {
    const rows = [cloud, local, localized]
    const confirm = vi.spyOn(ElMessageBox, 'confirm').mockImplementation(async (render) => {
      const box = () => render().children.find(node => node.type === ElCheckbox)
      expect(box().props.modelValue).toBe(false)
      expect(box().children.default().children).toContain('2 个 115 云盘文件')
      box().props['onUpdate:modelValue'](true)
      expect(box().props.modelValue).toBe(true)
      rows.push({ ...cloud, id: 'later' })
      return 'confirm'
    })
    expect(await confirmVideoDelete(rows)).toEqual(['cloud', 'copy'])
    confirm.mockImplementation(async (render) => {
      const box = render().children.find(node => node.type === ElCheckbox)
      expect(box.props.modelValue).toBe(false)
      expect(box.children.default().children).toContain('同时将关联的 115 云盘文件移入回收站')
      return 'confirm'
    })
    expect(await confirmVideoDelete([cloud])).toEqual([])
    expect(await confirmVideoDelete([localized])).toEqual([])
  })

  it('勾选后取消仍中断删除，重新确认时可以取消勾选', async () => {
    const confirm = vi.spyOn(ElMessageBox, 'confirm').mockImplementation(async (render) => {
      const change = render().children.find(node => node.type === ElCheckbox).props['onUpdate:modelValue']
      change(true)
      throw 'cancel'
    })
    await expect(confirmVideoDelete([cloud])).rejects.toBe('cancel')
    confirm.mockImplementation(async (render) => {
      const change = render().children.find(node => node.type === ElCheckbox).props['onUpdate:modelValue']
      change(true)
      change(false)
      return 'confirm'
    })
    expect(await confirmVideoDelete([cloud])).toEqual([])
  })

  it('批量结果仅统计确认回收的文件，未收到回执时提醒核对', () => {
    const deleted = { video_id: 'cloud', deleted: true }
    const data = { success_count: 1, failure_count: 0, results: [deleted] }
    expect(batchDeleteFeedback(data, 0)).toEqual({ type: 'success', message: '已删除 1 条视频' })
    expect(batchDeleteFeedback(data, 1)).toMatchObject({ type: 'warning', message: expect.stringContaining('未确认') })
    const mixed = {
      ...data,
      failure_count: 1,
      results: [{ ...deleted, cloud_recycled: true }, { video_id: 'copy', deleted: false, message: '115 账号校验失败' }]
    }
    const result = batchDeleteFeedback(mixed, 2)
    expect(result.type).toBe('warning')
    expect(result.message).toContain('1 个 115 云盘文件已移入回收站')
    expect(result.message).toContain('115 账号校验失败')
  })
})
