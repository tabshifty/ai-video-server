import request from './request'

export const searchTvMetadata = params => request.get('/admin/tv/metadata', { params })
export const scrapeTvMetadata = (id, data) => request.post(`/admin/tv/series/${id}/scrape`, data, { timeout: 0 })
export const editTvSeries = (id, data) => request.put(`/admin/tv/series/${id}`, data)
export const editTvWatchInterval = (id, data) => request.put(`/admin/tv/series/${id}/watch-interval`, data)
export const deleteTvSeries = (id, revision) => request.delete(`/admin/tv/series/${id}`, { data: { revision } })
export const editTvSeasonEnd = (id, data) => request.put(`/admin/tv/series/${id}/seasons`, data)
export const editTvEpisode = (id, episode, data) => request.put(`/admin/tv/series/${id}/episodes/${episode}`, data)
