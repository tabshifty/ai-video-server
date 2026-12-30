package repository

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/utils"
)

type TVBatchHead struct {
	ID       uuid.UUID  `json:"id"`
	SeriesID *uuid.UUID `json:"series_id"`
	Season   int        `json:"season"`
	Revision int64      `json:"revision"`
	Name     string     `json:"name"`
	Updated  time.Time  `json:"updated_at"`
}
type TVBatch struct {
	TVBatchHead
	Groups []TVGroup `json:"groups"`
	Rows   []TVRow   `json:"rows"`
}
type TVGroup struct {
	ID         uuid.UUID  `json:"id"`
	SeriesID   *uuid.UUID `json:"series_id"`
	Name       string     `json:"name"`
	Suggestion string     `json:"suggestion"`
	Year       int        `json:"year"`
	Season     int        `json:"season"`
	Offset     int        `json:"offset"`
	Directory  bool       `json:"directory"`
	Root       bool       `json:"root"`
	Parent     *uuid.UUID `json:"parent_id"`
	Confirmed  bool       `json:"confirmed"`
	Complete   bool       `json:"complete"`
	Watching   bool       `json:"watching"`
	Busy       bool       `json:"busy"`
	LastScan   *time.Time `json:"last_scan"`
	Scanned    int        `json:"scanned"`
	Added      int        `json:"added"`
	Problem    string     `json:"problem"`

	InheritedWatch       bool `json:"inherited_watch"`
	SeriesCompleted      bool `json:"series_completed"`
	SeriesRevision       int  `json:"series_revision"`
	WatchIntervalMinutes int  `json:"watch_interval_minutes"`
}
type TVDecision struct {
	ID      uuid.UUID `json:"id"`
	GroupID uuid.UUID `json:"group_id"`
	EpisodeInput
	Selected bool `json:"selected"`
	Ignored  bool `json:"ignored"`
}
type TVRow struct {
	SubtitleNames []string `json:"subtitle_names"`
	TVDecision
	Size          int64            `json:"size"`
	ReplaceTarget *TVReplaceTarget `json:"replace_target,omitempty"`
	Name          string           `json:"name"`
	Source        string           `json:"source"`
	Path          string           `json:"path"`
	Reason        string           `json:"reason"`
	Published     bool             `json:"published"`
	Failure       string           `json:"failure"`
	Conflict      string           `json:"conflict"`
	Occupied      string           `json:"occupied"`
	Manual        bool             `json:"manual"`
	File          cloud.DriveFile  `json:"-"`
}
type TVFolder struct {
	Account, Key, Source, Name, Directory string
	Root                                  bool
	Parent                                *uuid.UUID
}
type TVFile struct {
	SubtitleNames []string
	File          cloud.DriveFile
	Path          string
}
type TVEdits struct {
	Split    string       `json:"split"`
	Revision int64        `json:"revision"`
	Rows     []TVDecision `json:"rows"`
	Groups   []TVGroup    `json:"groups"`
}
type TVInspect func(context.Context, *cloud.DriveFile) error

func (r *VideoRepository) CreateTVBatch(ctx context.Context, u, s uuid.UUID, season int) (id uuid.UUID, err error) {
	if season < 0 || season > 999 {
		return id, ErrSeriesConflict
	}
	var series *uuid.UUID
	if s != uuid.Nil {
		series = &s
	}
	err = r.pool.QueryRow(ctx, "INSERT INTO tv_batches(owner_id,series_id,season) VALUES($1,$2,$3) RETURNING id", u, series, season).Scan(&id)
	return
}

const batchHeadSQL = `SELECT b.id,b.series_id,b.season,b.revision,COALESCE(s.title,(SELECT name FROM tv_batch_groups WHERE batch_id=b.id ORDER BY root DESC,name LIMIT 1),'新配集'),b.updated_at FROM tv_batches b LEFT JOIN tv_series s ON s.id=b.series_id WHERE b.owner_id=$1`

func scanHead(row pgx.Row) (h TVBatchHead, err error) {
	err = row.Scan(&h.ID, &h.SeriesID, &h.Season, &h.Revision, &h.Name, &h.Updated)
	return
}

func (r *VideoRepository) TVBatches(ctx context.Context, u uuid.UUID) ([]TVBatchHead, error) {
	rows, e := r.pool.Query(ctx, batchHeadSQL+" ORDER BY b.updated_at DESC", u)
	if e != nil {
		return nil, e
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (TVBatchHead, error) { return scanHead(row) })
}

func lockTVBatch(ctx context.Context, tx pgx.Tx, u, id uuid.UUID, rev int64) error {
	var current int64
	err := tx.QueryRow(ctx, "SELECT revision FROM tv_batches WHERE owner_id=$1 AND id=$2 FOR UPDATE", u, id).Scan(&current)
	if err != nil {
		return err
	}
	if rev != 0 && rev != current {
		return ErrSeriesConflict
	}
	return nil
}

func bumpTV(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	_, err := tx.Exec(ctx, "UPDATE tv_batches SET revision=revision+1,updated_at=now() WHERE id=$1", id)
	return err
}

func (r *VideoRepository) AddTVGroup(ctx context.Context, u, b uuid.UUID, folder TVFolder) (id uuid.UUID, err error) {
	err = pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if e := lockTVBatch(ctx, tx, u, b, 0); e != nil {
			return e
		}
		return insertGroup(ctx, tx, b, folder, &id)
	})
	return
}

func insertGroup(ctx context.Context, tx pgx.Tx, b uuid.UUID, f TVFolder, id *uuid.UUID) error {
	if f.Account == "" || f.Name == "" || f.Key == "" || f.Directory == "0" {
		return ErrSeriesConflict
	}
	err := tx.QueryRow(ctx, `INSERT INTO tv_batch_groups(batch_id,account_id,source_key,source,directory,name,root,parent_id,series_id,season,complete)
 SELECT id,$2,$3,$4,$5,$6,$7,$8,CASE WHEN NOT $7 AND $8::uuid IS NULL AND $4<>'manual' THEN series_id END,
 CASE WHEN NOT $7 AND $8::uuid IS NULL AND $4<>'manual' THEN season ELSE 0 END,$5=''
 FROM tv_batches WHERE id=$1 ON CONFLICT(batch_id,account_id,source_key) DO NOTHING RETURNING id`, b, f.Account, f.Key, f.Source, f.Directory, f.Name, f.Root, f.Parent).Scan(id)
	if err == pgx.ErrNoRows {
		return tx.QueryRow(ctx, "SELECT id FROM tv_batch_groups WHERE batch_id=$1 AND account_id=$2 AND source_key=$3", b, f.Account, f.Key).Scan(id)
	}
	if err != nil {
		return err
	}
	return bumpTV(ctx, tx, b)
}

func (r *VideoRepository) AddTVFiles(ctx context.Context, u, b, g uuid.UUID, files []TVFile) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if err := lockTVBatch(ctx, tx, u, b, 0); err != nil {
			return err
		}
		_, err := insertTVFiles(ctx, tx, b, g, files)
		return err
	})
}

// 重扫只补齐同组、同文件且未经人工处理的空季集号。仅返回新增行，避免追更自动发布旧候选。
func insertTVFiles(ctx context.Context, tx pgx.Tx, b, g uuid.UUID, files []TVFile) ([]uuid.UUID, error) {
	var account, source, seriesName string
	var season, offset int
	var confirmed bool
	var year int
	if err := tx.QueryRow(ctx, `SELECT account_id,source,season,number_offset,confirmed,COALESCE(s.title,''),COALESCE(s.year,0)
 FROM tv_batch_groups g LEFT JOIN tv_series s ON g.series_id=s.id WHERE g.batch_id=$1 AND g.id=$2`, b, g).Scan(&account, &source, &season, &offset, &confirmed, &seriesName, &year); err != nil {
		return nil, err
	}
	ids := []uuid.UUID{}
	batch := &pgx.Batch{}
	for _, item := range files {
		f := item.File
		if !f.Valid() || account != f.Account {
			return nil, ErrSeriesConflict
		}
		m := utils.MatchTVFile(f.Name, item.Path, season)
		if confirmed && m.Number > 0 {
			name := strings.TrimSuffix(f.Name, filepath.Ext(f.Name))
			title, released := utils.TVTitle(name)
			switch {
			case season > 0 && season != m.Season:
				m = utils.TVMatch{Reason: "与已确认的季号不同，请改配"}
			case year > 0 && released > 0 && year != released:
				m = utils.TVMatch{Reason: "与首播年份不符，请核对版本"}
			case title != "" && title != name && !strings.EqualFold(title, seriesName):
				m = utils.TVMatch{Reason: "与已确认剧名不符，请核对归属"}
			}
		}
		if m.Number != 0 && offset != 0 {
			m.Number += offset
			if m.Number < 1 || m.Number > 9999 {
				m.Number = 0
				m.Reason = "偏移后集号越界"
			} else {
				m.Reason += fmt.Sprintf("，集号偏移 %+d", offset)
			}
		}
		batch.Queue(`WITH rematched AS (
 UPDATE tv_batch_rows SET reason=$14,season=$15,number=$16,selected=$17,
 subtitle_names=COALESCE($19::text[],subtitle_names)
 WHERE batch_id=$1 AND group_id=$2 AND account_id=$3 AND file_id=$4
 AND parent=$5 AND pick=$6 AND sha=$7 AND filename=$8 AND folder=$9 AND size=$10
 AND NOT manual AND NOT ignored AND NOT published AND failure='' AND season=0 AND number=0
 AND $15>0 AND $16>0 AND NOT $18 RETURNING id
 ), refreshed AS (
 UPDATE tv_batch_rows SET subtitle_names=$19::text[] WHERE batch_id=$1 AND account_id=$3 AND file_id=$4
 AND $19::text[] IS NOT NULL AND subtitle_names IS DISTINCT FROM $19::text[] AND NOT EXISTS(SELECT FROM rematched)
 ), added AS (
 INSERT INTO tv_batch_rows(batch_id,group_id,account_id,file_id,parent,pick,sha,filename,folder,size,duration,seen_at,source,reason,season,number,selected,ignored,subtitle_names)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,COALESCE($19::text[],'{}'))
 ON CONFLICT(batch_id,account_id,file_id) DO NOTHING RETURNING id
 )
 SELECT id,true FROM added UNION ALL SELECT id,false FROM rematched`, b, g, account, f.ID, f.Parent, f.Pick, cloudVideoSHA(f.SHA), f.Name, item.Path, f.Size, f.Duration, f.SeenAt, source, m.Reason, m.Season, m.Number, !m.Ignored && m.Number > 0, m.Ignored, item.SubtitleNames)
	}
	if batch.Len() == 0 {
		return ids, nil
	}
	results := tx.SendBatch(ctx, batch)
	defer results.Close()
	changed := false
	for range files {
		var row uuid.UUID
		var added bool
		if e := results.QueryRow().Scan(&row, &added); e != nil {
			if e == pgx.ErrNoRows {
				continue
			}
			return nil, e
		}
		changed = true
		if added {
			ids = append(ids, row)
		}
	}
	if e := results.Close(); e != nil {
		return nil, e
	}
	if changed {
		return ids, bumpTV(ctx, tx, b)
	}
	return ids, nil
}

func (r *VideoRepository) TVBatch(ctx context.Context, u, id uuid.UUID) (b TVBatch, err error) {
	err = pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var e error
		b.TVBatchHead, e = scanHead(tx.QueryRow(ctx, batchHeadSQL+" AND b.id=$2", u, id))
		if e != nil {
			return e
		}
		rows, e := tx.Query(ctx, `SELECT g.id,g.series_id,g.name,g.season,g.number_offset,g.directory<>'',g.root,g.parent_id,g.confirmed,
 g.complete AND NOT g.queued,g.watching,NOT g.watching AND g.directory<>'' AND `+tvAutoWatch+`,
 COALESCE(s.completed,false),COALESCE(s.revision,0),COALESCE(s.watch_interval_minutes,30),
 g.queued OR g.lease IS NOT NULL,g.last_scan,g.scanned,g.added,g.problem
 FROM tv_batch_groups g LEFT JOIN tv_batch_groups p ON p.id=g.parent_id LEFT JOIN tv_series s ON s.id=g.series_id
 WHERE g.batch_id=$1 ORDER BY g.root DESC,g.name,g.id`, id)
		if e != nil {
			return e
		}
		b.Groups, e = pgx.CollectRows(rows, func(row pgx.CollectableRow) (TVGroup, error) {
			var g TVGroup
			err := row.Scan(&g.ID, &g.SeriesID, &g.Name, &g.Season, &g.Offset, &g.Directory, &g.Root, &g.Parent, &g.Confirmed,
				&g.Complete, &g.Watching, &g.InheritedWatch, &g.SeriesCompleted, &g.SeriesRevision, &g.WatchIntervalMinutes,
				&g.Busy, &g.LastScan, &g.Scanned, &g.Added, &g.Problem)
			parts := strings.Split(g.Name, " / ")
			g.Suggestion, g.Year = utils.TVTitle(parts[len(parts)-1])
			if g.Suggestion == "" && len(parts) > 1 {
				g.Suggestion, g.Year = utils.TVTitle(parts[len(parts)-2])
			}
			return g, err
		})
		if e != nil {
			return e
		}
		rows, e = tx.Query(ctx, `SELECT r.id,r.group_id,r.season,r.number,r.title,r.selected,r.ignored,r.filename,r.source,r.folder,r.reason,r.published,r.failure,r.manual,r.subtitle_names,
 r.account_id,r.file_id,r.parent,r.pick,r.sha,r.size,r.duration,r.seen_at,
 CASE WHEN v.id IS NOT NULL THEN '文件已关联到 '||v.title WHEN target.video_id IS NOT NULL THEN '该集已关联 '||target.file_name ELSE '' END,
 COALESCE(ep.title,''),
 CASE WHEN v.id IS NULL AND NOT target.localized AND NOT r.published AND NOT r.ignored
      AND g.complete AND NOT g.queued AND g.lease IS NULL THEN ep.id END,
 COALESCE(ep.revision,0),COALESCE(target.file_name,''),COALESCE(target.file_size,0),COALESCE(ep.invalid,false)
 FROM tv_batch_rows r JOIN tv_batch_groups g ON g.id=r.group_id
 LEFT JOIN video_cloud_sources direct ON direct.account_id=r.account_id AND direct.file_id=r.file_id
 LEFT JOIN video_cloud_sources same ON same.account_id=r.account_id AND same.sha1=r.sha AND same.sha1<>''
 LEFT JOIN videos v ON v.id=coalesce(direct.video_id,same.video_id)
 LEFT JOIN tv_episodes ep ON ep.series_id=g.series_id AND ep.season=r.season AND ep.number=r.number
 LEFT JOIN video_cloud_sources target ON target.video_id=ep.video_id
 WHERE r.batch_id=$1 ORDER BY r.ordinal`, id)
		if e != nil {
			return e
		}
		b.Rows, e = pgx.CollectRows(rows, func(row pgx.CollectableRow) (TVRow, error) {
			var p TVRow
			var title string
			var episode *uuid.UUID
			var target TVReplaceTarget
			f := &p.File
			err := row.Scan(&p.ID, &p.GroupID, &p.Season, &p.Number, &p.Title, &p.Selected, &p.Ignored, &p.Name, &p.Source, &p.Path, &p.Reason, &p.Published, &p.Failure, &p.Manual, &p.SubtitleNames,
				&f.Account, &f.ID, &f.Parent, &f.Pick, &f.SHA, &f.Size, &f.Duration, &f.SeenAt, &p.Occupied, &title,
				&episode, &target.Revision, &target.Name, &target.Size, &target.Invalid)
			p.Size = f.Size
			if episode != nil {
				target.EpisodeID = *episode
				p.ReplaceTarget = &target
			}
			f.Name = p.Name
			if p.Title == "" {
				p.Title = title
			}
			return p, err
		})
		return e
	})
	if err == nil {
		b.classify()
	}
	return
}

// 单文件来源没有剧目录，按首个可识别的文件建议搜索词，仍需人工确认。
func (b *TVBatch) classify() {
	suggestions := make(map[uuid.UUID]TVGroup)
	for _, p := range b.Rows {
		if _, ok := suggestions[p.GroupID]; ok || p.Ignored {
			continue
		}
		name := strings.TrimSuffix(p.Name, filepath.Ext(p.Name))
		title, year := utils.TVTitle(name)
		if title != "" && title != name {
			suggestions[p.GroupID] = TVGroup{Suggestion: title, Year: year}
		}
	}
	for i := range b.Groups {
		g := &b.Groups[i]
		if !g.Directory && (g.Name == "网盘补选" || g.Name == "分享转存" || g.Name == "磁力下载" || g.Name == "总目录散落文件") {
			g.Suggestion, g.Year = suggestions[g.ID].Suggestion, suggestions[g.ID].Year
		}
	}
	groups := map[uuid.UUID]TVGroup{}
	for _, g := range b.Groups {
		groups[g.ID] = g
	}
	type target struct {
		id   uuid.UUID
		s, n int
	}
	first := map[target]*TVRow{}
	for i := range b.Rows {
		p := &b.Rows[i]
		if p.Published || p.Ignored {
			continue
		}
		g := groups[p.GroupID]
		switch {
		case !g.Complete:
			p.Conflict = "扫描未完成"
		case g.SeriesID == nil:
			p.Conflict = "待指定电视剧"
		case p.Season <= 0 || p.Number <= 0:
			p.Conflict = "待指定季集"
		case p.Occupied != "":
			p.Conflict = p.Occupied
		case p.Selected:
			key := target{*g.SeriesID, p.Season, p.Number}
			if prev := first[key]; prev != nil {
				p.Conflict = "同集多个候选"
				prev.Conflict = p.Conflict
			} else {
				first[key] = p
			}
		}
	}
}

func (r *VideoRepository) EditTVBatch(ctx context.Context, u, id uuid.UUID, in TVEdits) error {
	if in.Revision <= 0 {
		return ErrSeriesConflict
	}
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if e := lockTVBatch(ctx, tx, u, id, in.Revision); e != nil {
			return e
		}
		for _, g := range in.Groups {
			if g.Season < 0 || g.Season > 999 || g.Offset < -9999 || g.Offset > 9999 {
				return ErrSeriesConflict
			}
			tag, e := tx.Exec(ctx, `UPDATE tv_batch_groups SET series_id=$3,season=$4,number_offset=$5,
 confirmed=$3::uuid IS NOT NULL,watching=CASE WHEN series_id IS DISTINCT FROM $3 THEN false ELSE watching END,
 watch_paused=CASE WHEN series_id IS DISTINCT FROM $3 THEN false ELSE watch_paused END,
 lease=NULL,lease_end=NULL WHERE batch_id=$1 AND id=$2 AND NOT root AND (series_id IS NOT DISTINCT FROM $3 OR NOT EXISTS(SELECT FROM tv_batch_rows WHERE group_id=$2 AND published))`, id, g.ID, g.SeriesID, g.Season, g.Offset)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return ErrSeriesConflict
			}
		}
		var split uuid.UUID
		if in.Split != "" {
			name := strings.TrimSpace(in.Split)
			if name == "" || len([]rune(name)) > 150 || len(in.Rows) == 0 {
				return ErrSeriesConflict
			}
			if e := insertGroup(ctx, tx, id, TVFolder{Account: "manual", Key: uuid.NewString(), Source: "manual", Name: name}, &split); e != nil {
				return e
			}
		}
		for _, p := range in.Rows {
			if split != uuid.Nil {
				p.GroupID = split
			}
			if p.Season < 0 || p.Season > 999 || p.Number < 0 || p.Number > 9999 || len([]rune(p.Title)) > 200 {
				return ErrSeriesConflict
			}
			tag, e := tx.Exec(ctx, `UPDATE tv_batch_rows r SET group_id=$3,season=$4,number=$5,title=$6,selected=$7,ignored=$8,manual=true,failure=''
 WHERE batch_id=$1 AND id=$2 AND NOT published AND EXISTS(SELECT FROM tv_batch_groups g WHERE g.batch_id=$1 AND g.id=$3 AND NOT root AND (r.group_id=$3 OR g.complete AND EXISTS(SELECT FROM tv_batch_groups old WHERE old.id=r.group_id AND old.complete)))`, id, p.ID, p.GroupID, p.Season, p.Number, strings.TrimSpace(p.Title), p.Selected, p.Ignored)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return ErrSeriesConflict
			}
		}
		return bumpTV(ctx, tx, id)
	})
}

// PublishTVBatch 先在事务外复核文件，再锁版本。每行独立保存点，单项失败不影响其它已确认集。
func (r *VideoRepository) PublishTVBatch(ctx context.Context, u, id uuid.UUID, rev int64, ids []uuid.UUID, inspect TVInspect) (int, error) {
	return r.publishTV(ctx, u, id, rev, ids, inspect, nil)
}

func (r *VideoRepository) publishTV(ctx context.Context, u, id uuid.UUID, rev int64, ids []uuid.UUID, inspect TVInspect, guard func(pgx.Tx, TVRow) error) (int, error) {
	b, err := r.TVBatch(ctx, u, id)
	if err != nil {
		return 0, err
	}
	if b.Revision != rev {
		return 0, ErrSeriesConflict
	}
	targets := map[uuid.UUID]bool{}
	for _, v := range ids {
		targets[v] = true
	}
	pending := []TVRow{}
	for _, p := range b.Rows {
		if p.Published || p.Ignored || !p.Selected || p.Conflict != "" || ids != nil && !targets[p.ID] {
			continue
		}
		p.Failure = ""
		pending = append(pending, p)
	}
	return r.commitTVRows(ctx, u, b, pending, inspect, func(tx pgx.Tx, series uuid.UUID, p TVRow) error {
		if guard != nil {
			if e := guard(tx, p); e != nil {
				return e
			}
		}
		return saveEpisode(ctx, tx, u, series, p.EpisodeInput, &p.File)
	})
}

// commitTVRows 在事务外串行复核文件，批次与扫描状态过期时整批拒绝，文件写入失败只回滚当前行。
func (r *VideoRepository) commitTVRows(ctx context.Context, u uuid.UUID, b TVBatch, pending []TVRow, inspect TVInspect, apply func(pgx.Tx, uuid.UUID, TVRow) error) (int, error) {
	if len(pending) == 0 {
		return 0, nil
	}
	series := map[uuid.UUID]uuid.UUID{}
	for _, g := range b.Groups {
		if g.SeriesID != nil {
			series[g.ID] = *g.SeriesID
		}
	}
	for i := range pending {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		p := &pending[i]
		if p.Failure != "" {
			continue
		}
		if e := inspect(ctx, &p.File); e != nil {
			p.Failure = "文件核验失败，请检查原件和 115 登录后重试"
		}
	}
	count := 0
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		if e := lockTVBatch(ctx, tx, u, b.ID, b.Revision); e != nil {
			return e
		}
		// 扫描领取不修改批次版本，需再核对分组是否仍完整并锁定到提交。
		checked := make(map[uuid.UUID]bool)
		for _, p := range pending {
			if checked[p.GroupID] {
				continue
			}
			tag, e := tx.Exec(ctx, `SELECT 1 FROM tv_batch_groups WHERE id=$1 AND series_id=$2 AND complete AND NOT queued
 AND ($3 OR lease IS NULL) FOR UPDATE`, p.GroupID, series[p.GroupID], p.ReplaceTarget == nil)
			if e != nil {
				return e
			}
			if tag.RowsAffected() != 1 {
				return ErrSeriesConflict
			}
			checked[p.GroupID] = true
		}
		for _, p := range pending {
			if p.Failure == "" {
				e := pgx.BeginFunc(ctx, tx, func(sp pgx.Tx) error {
					return apply(sp, series[p.GroupID], p)
				})
				if e != nil {
					p.Failure = "文件或目标已变化，请重新核对"
				}
			}
			_, e := tx.Exec(ctx, "UPDATE tv_batch_rows SET failure=$2,published=$3 WHERE id=$1", p.ID, p.Failure, p.Failure == "")
			if e != nil {
				return e
			}
			if p.Failure == "" {
				count++
				if _, e = tx.Exec(ctx, "UPDATE tv_batch_groups SET confirmed=true WHERE id=$1", p.GroupID); e != nil {
					return e
				}
			}
		}
		return bumpTV(ctx, tx, b.ID)
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}
