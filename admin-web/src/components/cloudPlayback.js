import request from '../api/request'

export function playbackURL(path, origin) {
  const base = new URL(request.getUri({ url: '/' }), origin)
  const url = new URL(request.getUri({ url: path }), origin)
  if (url.origin !== base.origin) throw new Error('播放地址来源无效')
  return url
}

export async function attachCloudPlayer(media, path, signal, onFailure) {
  const { default: Hls } = await import('hls.js')
  if (signal.aborted) return
  if (!Hls.isSupported()) throw new Error('浏览器不支持媒体源扩展')
  const url = playbackURL(path, location.href)
  const player = new Hls({
    maxBufferLength: 20,
    xhrSetup(xhr, src) {
      if (new URL(src, location.href).origin !== url.origin) throw new Error('无效资源')
      xhr.setRequestHeader('Authorization', 'Bearer ' + localStorage.getItem('admin_token'))
    }
  })
  signal.addEventListener('abort', () => player.destroy(), { once: true })
  player.on(Hls.Events.ERROR, (_, data) => {
    if (!signal.aborted && data.fatal) onFailure('播放失败，请检查 115 登录状态、转码结果或重新选择文件。')
  })
  player.loadSource(url.href)
  player.attachMedia(media)
}
