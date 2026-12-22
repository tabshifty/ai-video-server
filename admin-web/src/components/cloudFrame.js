import request from '../api/request'

export async function captureCloudFrame(id, media) {
  if (!id || !media || media.seeking || media.readyState < 2 || !media.videoWidth || !media.videoHeight) {
    throw new Error('请等待当前画面加载完成')
  }
  const canvas = document.createElement('canvas')
  canvas.width = media.videoWidth
  canvas.height = media.videoHeight
  let image
  try {
    const context = canvas.getContext('2d')
    if (context) {
      context.drawImage(media, 0, 0)
      image = await new Promise(resolve => canvas.toBlob(resolve, 'image/jpeg', 0.9))
    }
  } catch {
    throw new Error('浏览器无法读取当前画面，请重试或上传封面')
  }
  if (!image?.size) throw new Error('截帧失败，请重试')
  const form = new FormData()
  form.append('file', image, 'frame.jpg')
  return request.post('/admin/cloud-drive/videos/' + id + '/cover?source=frame', form)
}
