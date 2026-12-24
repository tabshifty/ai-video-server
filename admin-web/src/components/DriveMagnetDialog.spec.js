import { readFileSync } from 'node:fs'
import { expect, it } from 'vitest'

const source = readFileSync(new URL('./DriveMagnetDialog.vue', import.meta.url), 'utf8')

it('磁力链复用网盘目录选择器，支持恢复默认并回显原任务保存目录', () => {
  expect(source).toContain('<CloudFolderPicker @select="target = $event"')
  expect(source).toContain('@click="target = null">恢复默认目录')
  expect(source).toContain('target: target.value || undefined')
  expect(source).toContain("task.target_path || '115 默认目录'")
  expect(source).toContain('已沿用原任务')
})
