import { computed, ref, watch } from 'vue'

export function useFC2Check(api) {
  const input = ref('')
  const code = computed(() => {
    const match = /^(?:FC2[-_ ]?(?:PPV[-_ ]?)?)?(\d{5,9})$/i.exec(input.value.trim())
    return match && Number(match[1]) > 0 ? 'FC2-PPV-' + match[1] : ''
  })
  const pending = ref(false)
  const message = ref('')
  const results = ref([])
  function clear() {
    message.value = ''
    results.value = []
  }
  watch(input, clear, { flush: 'sync' })

  async function check() {
    if (pending.value || !code.value) return
    pending.value = true
    clear()
    try {
      const data = await api.post('/admin/av-scrape/fc2/check', { code: code.value }, { timeout: 120000 })
      results.value = data?.results || []
      if (!results.value.length) message.value = '没有可检测的来源，请核对启用站点和 FC2 默认顺序。'
    } catch (e) {
      message.value = e?.code === 1 ? e.message : '检测失败，请检查站点配置和网络后重试。'
    } finally {
      pending.value = false
    }
  }
  return { input, code, pending, message, results, check }
}
