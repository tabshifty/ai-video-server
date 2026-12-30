package repository

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
)

// TVReplaceTarget 仅在候选文件未被占用、对应分集已有云端来源且扫描结束时返回。
type TVReplaceTarget struct {
	EpisodeID uuid.UUID `json:"episode_id"`
	Revision  int       `json:"revision"`
	Name      string    `json:"name"`
	Size      int64     `json:"size"`
	Invalid   bool      `json:"invalid"`
}

// TVReplacement 将一次显式选择限定到预览时的候选与分集版本，不接受客户端传入的网盘文件身份。
type TVReplacement struct {
	ID        uuid.UUID `json:"id"`
	EpisodeID uuid.UUID `json:"episode_id"`
	Revision  int       `json:"revision"`
}

// TVReplacementSources 根据预览时的分集和版本读取两份清单所需的账号和取源码，已失效的旧源不再探测。
func (r *VideoRepository) TVReplacementSources(ctx context.Context, u, batch uuid.UUID, item TVReplacement) (current, candidate cloud.DriveFile, err error) {
	err = r.pool.QueryRow(ctx, `SELECT old.account_id, CASE WHEN e.invalid THEN '' ELSE old.pick_code END, r.account_id, r.pick
 FROM tv_batches b JOIN tv_batch_rows r ON r.batch_id=b.id
 JOIN tv_batch_groups g ON g.id=r.group_id AND g.batch_id=b.id
 JOIN tv_episodes e ON e.series_id=g.series_id AND e.season=r.season AND e.number=r.number
 JOIN video_cloud_sources old ON old.video_id=e.video_id AND NOT old.localized
 WHERE b.owner_id=$1 AND b.id=$2 AND r.id=$3 AND e.id=$4 AND e.revision=$5
 AND NOT r.ignored AND NOT r.published AND g.complete AND NOT g.queued AND g.lease IS NULL`,
		u, batch, item.ID, item.EpisodeID, item.Revision).Scan(&current.Account, &current.Pick, &candidate.Account, &candidate.Pick)
	if err == pgx.ErrNoRows {
		err = ErrSeriesConflict
	}
	return
}

// ReplaceTVBatch 仅允许显式选定的同剧同季分集换源。普通配集的默认勾选不构成换源授权。
func (r *VideoRepository) ReplaceTVBatch(ctx context.Context, u, id uuid.UUID, rev int64, items []TVReplacement, inspect TVInspect) (int, error) {
	if rev <= 0 || len(items) == 0 {
		return 0, ErrSeriesConflict
	}
	b, err := r.TVBatch(ctx, u, id)
	if err != nil {
		return 0, err
	}
	if b.Revision != rev || len(items) > len(b.Rows) {
		return 0, ErrSeriesConflict
	}
	requested := make(map[uuid.UUID]TVReplacement, len(items))
	episodes := make(map[uuid.UUID]bool, len(items))
	for _, item := range items {
		if item.ID == uuid.Nil || item.EpisodeID == uuid.Nil || item.Revision <= 0 || episodes[item.EpisodeID] || requested[item.ID].ID != uuid.Nil {
			return 0, ErrSeriesConflict
		}
		requested[item.ID] = item
		episodes[item.EpisodeID] = true
	}
	groups := make(map[uuid.UUID]TVGroup, len(b.Groups))
	for _, g := range b.Groups {
		groups[g.ID] = g
	}
	var series uuid.UUID
	var season int
	pending := make([]TVRow, 0, len(items))
	for _, row := range b.Rows {
		item, ok := requested[row.ID]
		if !ok {
			continue
		}
		g := groups[row.GroupID]
		if row.Published || row.Ignored || !g.Complete || g.Busy || g.SeriesID == nil || row.Season <= 0 || row.Number <= 0 {
			return 0, ErrSeriesConflict
		}
		if len(pending) > 0 && (series != *g.SeriesID || season != row.Season) {
			return 0, ErrSeriesConflict
		}
		series, season = *g.SeriesID, row.Season
		row.Failure = ""
		if t := row.ReplaceTarget; t == nil || t.EpisodeID != item.EpisodeID || t.Revision != item.Revision {
			row.Failure = "文件或原关联已变化，请重新核对"
		}
		pending = append(pending, row)
	}
	if len(pending) != len(items) {
		return 0, ErrSeriesConflict
	}
	return r.commitTVRows(ctx, u, b, pending, inspect, func(tx pgx.Tx, series uuid.UUID, p TVRow) error {
		t := p.ReplaceTarget
		return repairEpisode(ctx, tx, series, t.EpisodeID, EpisodeRepair{Action: "replace", Revision: t.Revision}, &p.File)
	})
}
