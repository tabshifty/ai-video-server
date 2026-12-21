import request from './request'

const base = '/admin/av-collections'
export const listAVCollections = (params) => request.get(base, { params })
export const saveAVCollection = (id, body) => id ? request.put(`${base}/${id}`, body) : request.post(base, body)
export const deleteAVCollection = (id) => request.delete(`${base}/${id}`)
export const listAVCandidates = (id, params) => request.get(`${base}/${id}/videos`, { params })
export const changeAVMembers = (id, action, ids) =>
  request.post(`${base}/${id}/videos`, { action, video_ids: ids })
