import { ref } from 'vue'

export function sessionHint(message) {
  return ({
    需要登录: '请到官网重新登录，更新 Cookie 后再检测。',
    需要年龄验证: '请先在官网完成年龄验证，再更新该站点的 Cookie。',
    需要人机验证: '请在官网人工完成验证。部分验证与浏览器及网络出口绑定，复制 Cookie 后仍可能受限。',
    地区限制: '站点限制当前地区访问，请核对站点服务范围。',
    访问受限: '请核对访问权限和请求频率，稍后再试。',
    没有匹配: '请换一个确定已收录的番号。未命中无法判断会话是否有效。',
    会话不可用: '请更新 Cookie 或检查服务端密钥。',
  })[message] || ''
}

export function useAVSession(api, site) {
  const path = '/admin/av-scrape/session/' + site
  const status = ref({})
  const cookie = ref('')
  const code = ref('')
  const pending = ref('')
  const message = ref('')
  const result = ref(null)
  async function run(action) {
    if (pending.value) return
    pending.value = action
    message.value = ''
    result.value = null
    try {
      if (action === 'check') {
        result.value = await api.post(path + '/check', { code: code.value.trim() }, { timeout: 100000 })
        message.value = result.value.message
        return
      }
      if (action === 'save') {
        const saving = api.put(path, { cookie: cookie.value })
        cookie.value = ''
        status.value = await saving
      } else if (action === 'clear') {
        status.value = await api.delete(path)
      } else {
        status.value = await api.get(path)
      }
      message.value = status.value.message || ({ save: '已保存，请用番号检测', clear: '已清除管理端会话' })[action] || ''
    } catch (error) {
      message.value = error?.code === 1 ? error.message : '站点会话操作失败，请检查网络后重试'
    } finally {
      if (action === 'save' || action === 'clear') cookie.value = ''
      pending.value = ''
    }
  }
  return { status, cookie, code, pending, message, result, run }
}
