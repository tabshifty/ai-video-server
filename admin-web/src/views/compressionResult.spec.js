import { describe, expect, it } from 'vitest'
import { compressionRows } from './compressionResult'

describe('视频压缩结果', () => {
  it('历史任务无数据时不显示为零收益', () => {
    expect(compressionRows(null)).toEqual([])
    expect(compressionRows({mode:'reuse'})).toContainEqual(['空间变化','未知'])
  })
  it('区分零收益、节省与反增，保留真实处理原因', () => {
    for (const [n,label] of [[1024,'未变化'],[512,'节省 512 B（50.0%）'],[1536,'增加 512 B（50.0%）']]) {
      const rows = compressionRows({ mode:'compatibility', reason:'需要兼容', input_bytes:1024, output_bytes:n, codec:'h264' })
      expect(rows).toContainEqual(['空间变化',label])
      expect(rows).toContainEqual(['选择原因','需要兼容'])
    }
  })
  it('区分试压与复验，缺失时不虚构分数', () => {
    expect(compressionRows({mode:'hardware',samples:{final:[92.25,96]}})).toContainEqual(['成片复验','最低 92.3 · 平均 94.1'])
    expect(compressionRows({mode:'audio'})).toContainEqual(['成片复验','未测'])
  })
  it('显示实际字节数，长原因完整保留，历史字段异常时仍可查看', () => {
    const reason = '画质复验未达标，保留原视频流。'.repeat(40)
    const rows = compressionRows({
      mode: 'remux', input_bytes: 2048, output_bytes: 1024,
      samples: { trials: {} }, reason
    })
    expect(rows).toContainEqual(['输入 → 输出', '2.0 KiB（2,048 字节） → 1.0 KiB（1,024 字节）'])
    expect(rows).toContainEqual(['试压档位', '未测'])
    expect(rows).toContainEqual(['选择原因', reason])
  })
})
