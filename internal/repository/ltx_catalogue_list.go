package repository

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
)

// ErrLTXFilter 不接受客户端传入的任意排序、范围或任务状态。
var ErrLTXFilter = errors.New("资源筛选或分页参数无效")

const ltxTodayNew = `NOT r.historical AND (r.first_seen_at AT TIME ZONE 'Asia/Shanghai')::date=` + ltxToday

func ltxFilter(f models.LTXCatalogueFilter) (string, string, error) {
	if f.Page <= 0 || f.Page > 1_000_000 || f.PageSize <= 0 || f.PageSize > 100 || len(f.Query) > 1000 ||
		!slices.Contains([]string{"", "ed2k", "magnet"}, f.Protocol) ||
		!slices.Contains([]string{"", "unchecked", "available", "waiting_links", "matched", "review", "queued", "downloading", "blocked", "failed", "linked", "ignored"}, f.State) {
		return "", "", ErrLTXFilter
	}
	where := "r.active"
	switch f.Scope {
	case "":
	case "removed":
		where = "NOT r.active"
	case "history":
		where += " AND r.historical"
	case "new":
		where += " AND NOT r.historical"
	case "today":
		where += " AND " + ltxTodayNew
	case "tasks":
		where += " AND e.task_id IS NOT NULL"
	case "background_wait":
		where += " AND e.state='downloading' AND EXISTS(SELECT FROM cloud_download_tasks t WHERE t.id=e.task_id AND " + ltxBackgroundWait + ")"
	case "covered":
		where += " AND e.state IN ('matched','linked')"
	case "daily_today":
		where = "e.charged_date=" + ltxToday
	case "new_today":
		where = "NOT r.historical AND e.charged_date=" + ltxToday
	case "history_today":
		where = "r.historical AND e.charged_date=" + ltxToday
	case "new_pending":
		where += " AND ((e.state='available' AND NOT r.historical) OR (e.state IN ('queued','blocked') AND e.origin='new'))"
	case "history_pending":
		where += " AND ((e.state='available' AND r.historical) OR (e.state IN ('queued','blocked') AND e.origin='history'))"
	default:
		return "", "", ErrLTXFilter
	}
	if f.ID > 0 {
		where = "TRUE"
	}
	ordering := map[string]string{"": "r.added_at", "added_at": "r.added_at", "score": "r.score", "date": "r.date"}[f.Sort]
	if ordering == "" || !slices.Contains([]string{"", "desc", "asc"}, f.Order) {
		return "", "", ErrLTXFilter
	}
	if f.Order == "asc" {
		ordering += " ASC"
	} else {
		ordering += " DESC"
	}
	return where, ordering + " NULLS LAST,r.code", nil
}

// LTXCatalogue 在同一只读快照内搜索原号、修正番号或资料字段并分页，不把多链接拆成多个资源。
func (r *VideoRepository) LTXCatalogue(ctx context.Context, f models.LTXCatalogueFilter) ([]models.LTXResourceRow, int, models.LTXCatalogueStats, error) {
	var stats models.LTXCatalogueStats
	where, order, err := ltxFilter(f)
	if err != nil {
		return nil, 0, stats, err
	}
	base := ` FROM ltx_resources r LEFT JOIN ltx_entries e ON e.resource_id=r.id WHERE ` + where + `
 AND ($1::bigint=0 OR r.id=$1)
 AND ($2='' OR strpos(lower(concat_ws(E'\n',r.code,e.effective_code,r.title,r.title_zh,r.actors,r.maker)),lower($2))>0)
 AND ($3='' OR EXISTS(SELECT 1 FROM ltx_links l WHERE l.resource_id=r.id AND l.active AND l.protocol=$3 AND l.error=''))
 AND ($4='' OR COALESCE(e.state,'unchecked')=$4)`
	args := []any{f.ID, strings.TrimSpace(f.Query), f.Protocol, f.State}
	out := make([]models.LTXResourceRow, 0, f.PageSize)
	total := 0
	err = pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if f.ID == 0 {
			if err := tx.QueryRow(ctx, "SELECT count(*)"+base, args...).Scan(&total); err != nil {
				return err
			}
			if err := tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE `+ltxTodayNew+`),
 COALESCE(sum(bytes),0),count(*) FILTER(WHERE bytes IS NULL),(SELECT version FROM ltx_sync_settings)
 FROM ltx_resources r LEFT JOIN (SELECT resource_id,max(size_bytes) bytes FROM ltx_links WHERE active AND error='' GROUP BY resource_id) sizes
 ON sizes.resource_id=r.id WHERE r.active`).Scan(&stats.Total, &stats.Today, &stats.KnownBytes, &stats.UnknownCount, &stats.Version); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, `SELECT r.id,r.code,r.title,r.title_zh,r.actors,COALESCE(r.date::text,''),r.maker,r.cover,r.url,r.score,r.votes,r.shot,COALESCE(r.added_at::text,''),r.director,r.active,r.historical,r.first_seen_at,r.version,
 COALESCE((SELECT jsonb_agg(jsonb_build_object('id',l.id,'protocol',l.protocol,'file_name',l.file_name,'size_bytes',l.size_bytes,'position',l.position,'error',l.error) ORDER BY l.position)
 FROM ltx_links l WHERE l.resource_id=r.id AND l.active),'[]')`+base+" ORDER BY "+order+" LIMIT $5 OFFSET $6", append(args, f.PageSize, (f.Page-1)*f.PageSize)...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v models.LTXResourceRow
			if err := rows.Scan(&v.ID, &v.Code, &v.Title, &v.TitleZH, &v.Actors, &v.Date, &v.Maker, &v.Cover, &v.URL, &v.Score, &v.Votes, &v.Shot, &v.AddedAt, &v.Director, &v.Active, &v.Historical, &v.FirstSeenAt, &v.Version, &v.Links); err != nil {
				return err
			}
			out = append(out, v)
		}
		return rows.Err()
	})
	return out, total, stats, err
}
