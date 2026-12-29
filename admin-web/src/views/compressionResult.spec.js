import { describe, expect, it } from 'vitest'
import { normalizeVideoViewSnapshot } from './videoList.helpers'
import { compressionRows, storageMessage } from './compressionResult'

describe('视频压缩结果', () => {
  it('必要转换直接编码的档位不算试压，保留复验分数', () => {
    const rows = compressionRows({mode:'compatibility',samples:{direct_kbps:1500,final:[92,96]}})
    expect(rows).toContainEqual(['试压档位','无需试压'])
    expect(rows).toContainEqual(['直接编码','1500 kbps · 保留成片复验'])
    expect(rows).toContainEqual(['成片复验','最低 92.0 · 平均 94.0'])
  })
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
  it('必要兼容版如实展示低于 90 分的复验结果和体积增加', () => {
    const rows = compressionRows({ mode: 'compatibility', playback_fallback: true, codec: 'h264', input_bytes: 1024, output_bytes: 1536, samples: { final: [78, 88] } })
    expect(rows).toContainEqual(['实际处理', '兼容播放版 · H264'])
    expect(rows).toContainEqual(['空间变化', '增加 512 B（50.0%）'])
    expect(rows).toContainEqual(['成片复验', '最低 78.0 · 平均 83.0'])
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


describe('长视频空间优化', () => {
  it('保存大文件优先排序并标注试压失败时的结果', () => {
    expect(normalizeVideoViewSnapshot({ sort_by: 'storage', sort_order: 'desc' }, [], [])).toMatchObject({ sort_by: 'storage', sort_order: 'desc' })
    const text = storageMessage({ input_bytes: 2147483648, min_saving: 536870912, max_saving: 1073741824, codec: 'hevc', rates_kbps: [1200, 2000] })
    expect(text).toContain('512 MiB～1.0 GiB')
    expect(text).toContain('HEVC')
    expect(text).toContain('保留原文件')
    expect(text).toContain('10%')
    expect(text).toContain('每段 VMAF 复验均不低于 90')
    expect(text).not.toContain('8bit SDR')
    expect(storageMessage({ converts_sdr: true, input_bytes: 2000, min_saving: 300, max_saving: 500, codec: 'h264', rates_kbps: [650, 1100] })).toContain('将转为 8bit SDR')
  })
  it('单档预估只显示一个节省值', () => {
    expect(storageMessage({ input_bytes: 2048, min_saving: 512, max_saving: 512, codec: 'h264', rates_kbps: [1350] })).not.toContain('～')
  })
})
