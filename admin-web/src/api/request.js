import { loginURL } from '../router/historyBase'
import axios from 'axios'
import { ElMessage, ElMessageBox } from 'element-plus'

const request = axios.create({
  baseURL: import.meta.env.VITE_API_BASE || '/api/v1',
  timeout: 30000
})

let authRedirecting = false

function isAuthPayloadError(code, msg) {
  if (code === 401 || code === 403) return true
  const text = String(msg || '').toLowerCase()
  if (text.includes('token') || text.includes('authorization') || text.includes('admin only')) {
    return true
  }
  return false
}

function handleAuthExpired(message) {
  localStorage.removeItem('admin_token')
  localStorage.removeItem('admin_user_role')
  const url = loginURL(location, import.meta.env.BASE_URL)
  if (!url || authRedirecting) return
  authRedirecting = true
  ElMessage.error(message || '登录状态已失效，请重新登录')
  setTimeout(() => location.replace(url), 100)
}

request.interceptors.request.use((config) => {
  const token = localStorage.getItem('admin_token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

request.interceptors.response.use(
  (resp) => {
    const payload = resp.data
    if (!payload || typeof payload.code === 'undefined') {
      return resp.data
    }
    const ticket = payload.data?.cloud_batch_confirmation
    if (payload.code === 409 && ticket && resp.config.method === 'post' &&
      ['/admin/cloud-downloads/batch', '/admin/cloud-downloads/ingest-batches', '/admin/cloud-drive/short-ingest-batches'].includes(resp.config.url) &&
      !resp.config.headers['X-Cloud-Batch-Confirm']) {
      return ElMessageBox.confirm(payload.msg, '确认本地下载', {
        type: 'warning', confirmButtonText: '加入队列', cancelButtonText: '取消'
      }).then(() => {
        resp.config.headers['X-Cloud-Batch-Confirm'] = ticket
        return request.request(resp.config)
      }, () => { throw new Error('已取消，未创建下载任务') })
    }
    if (payload.code !== 0) {
      if (isAuthPayloadError(payload.code, payload.msg)) {
        handleAuthExpired(payload.msg)
      }
      const err = new Error(payload.msg || 'request failed')
      err.code = payload.code
      err.data = payload.data
      throw err
    }
    return payload.data
  },
  (error) => {
    if (error?.response?.status === 401) {
      const msg = error?.response?.data?.msg
      handleAuthExpired(typeof msg === 'string' && msg.trim() !== '' ? msg.trim() : '登录状态已失效，请重新登录')
    }
    return Promise.reject(error)
  }
)

export default request
