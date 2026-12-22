package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/models"
	"video-server/internal/repository"
)

// SearchMovieCandidates 与管理端预览使用相同的语言和评分规则。
func (s *ScraperService) SearchMovieCandidates(ctx context.Context, path string) ([]map[string]any, error) {
	return s.PreviewMovie(ctx, path, 0)
}

// SyncMovieMetadata 兼容原有按编号确认接口。
func (s *ScraperService) SyncMovieMetadata(ctx context.Context, id uuid.UUID, tmdb int) error {
	return s.ConfirmMovie(ctx, ConfirmScrapeInput{VideoID: id, TMDBID: tmdb})
}

// ConfirmMovie 重新获取详情，管理端只传入实际编辑过的覆盖值。
func (s *ScraperService) ConfirmMovie(ctx context.Context, in ConfirmScrapeInput) error {
	d, err := s.movieDetail(ctx, in.TMDBID)
	if err != nil {
		return err
	}
	_, err = s.saveMovie(ctx, d, in, uuid.Nil)
	return err
}

// ScrapeMovieUpload 兼容原有同步调用。后台入库统一由电影任务认领。
func (s *ScraperService) ScrapeMovieUpload(ctx context.Context, id uuid.UUID, path, filename string) (ScrapeResult, error) {
	if filename == "" {
		filename = path
	}
	return s.matchMovie(ctx, models.MovieJob{VideoID: id, Input: filename})
}

func (s *ScraperService) matchMovie(ctx context.Context, j models.MovieJob) (ScrapeResult, error) {
	v, err := s.repo.GetVideoByID(ctx, j.VideoID)
	if err != nil {
		return ScrapeResult{}, err
	}
	m := parseMovie(j.Input)
	if (weakName.MatchString(m.Title) || m.Title == "") && m.TMDB == 0 && m.IMDb == "" && v.Title != "" {
		m = parseMovie(v.Title)
	}
	rows, err := s.movieCandidates(ctx, m, v.DurationSeconds)
	if err != nil {
		return ScrapeResult{}, err
	}
	d, err := chooseMovie(rows)
	if err != nil {
		return ScrapeResult{}, err
	}
	id := asInt(d["id"])
	if _, exists, e := s.repo.FindVideoByTypeTMDB(ctx, "movie", id, j.VideoID); e != nil {
		return ScrapeResult{}, e
	} else if exists {
		return ScrapeResult{}, fmt.Errorf("%w，库中已有此电影", errMovieReview)
	}
	if _, ok := d["aliases"]; !ok {
		full, e := s.movieDetail(ctx, id)
		if e != nil {
			return ScrapeResult{}, e
		}
		full["match_score"] = movieScore(m, full, v.DurationSeconds)
		if asInt(full["match_score"]) < 85 {
			return ScrapeResult{}, errMovieReview
		}
		d = full
	}
	d["match_input"] = map[string]any{"title": m.Title, "other_title": m.Other, "year": m.Year, "region": m.Region, "resolution": m.Resolution, "source": m.Source, "codec": m.Codec}
	return s.saveMovie(ctx, d, ConfirmScrapeInput{VideoID: j.VideoID, TMDBID: id}, j.ID)
}

func (s *ScraperService) saveMovie(ctx context.Context, d map[string]any, in ConfirmScrapeInput, job uuid.UUID) (ScrapeResult, error) {
	f := s.movieFields(ctx, d, in)
	if f.titleZH == "" {
		return ScrapeResult{}, errMovieReview
	}
	meta := withLocalizedScrapeMetadata(map[string]any{"tmdb": d, "release_date": chooseStr(in.ReleaseDate, asString(d["release_date"]))}, f)
	if v := asString(d["cn_release_date"]); v != "" {
		meta["cn_release_date"] = v
	}
	if in.Metadata != nil {
		meta["manual"] = in.Metadata
	}
	u := models.MovieUpdate{VideoID: in.VideoID, TMDBID: in.TMDBID, JobID: job, Title: f.titleZH, Description: f.descriptionZH, Metadata: meta,
		Poster: chooseStr(in.PosterURL, asString(d["poster_path"])), Backdrop: chooseStr(in.BackdropURL, asString(d["backdrop_path"]))}
	if err := s.repo.SaveMovie(ctx, u); err != nil {
		return ScrapeResult{}, err
	}
	return ScrapeResult{TMDBID: in.TMDBID, Title: u.Title, Description: u.Description, Metadata: meta}, nil
}

// RunMovieJobs 每类任务仅一个消费循环。演员补全和图片失败均不阻塞识别或播放。
func (s *ScraperService) RunMovieJobs(ctx context.Context, r *repository.VideoRepository, logger *slog.Logger, kind string) {
	for ctx.Err() == nil {
		j, err := r.ClaimMovieJob(ctx, kind)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
				logger.Warn("读取电影资料任务失败", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
				continue
			}
		}
		task, cancel := context.WithTimeout(ctx, 12*time.Minute)
		err = s.processMovieJob(task, r, j)
		cancel()
		if err == nil || ctx.Err() != nil {
			continue
		}
		review := errors.Is(err, errMovieReview)
		msg := "资料请求或写入失败，请检查 TMDB 密钥、代理和网络"
		if review {
			msg = err.Error()
		}
		logger.Warn("电影资料任务未完成", "video_id", j.VideoID, "kind", kind, "error", err)
		if e := r.FailMovieJob(ctx, j.ID, review, msg); e != nil {
			logger.Warn("记录电影任务失败", "error", e)
		}
	}
}

type movieJobWriter interface {
	FinishMovieJob(context.Context, models.MovieJob, string, []uuid.UUID) error
}

func (s *ScraperService) processMovieJob(ctx context.Context, r movieJobWriter, j models.MovieJob) error {
	switch j.Kind {
	case "match":
		_, err := s.matchMovie(ctx, j)
		return err
	case "actors":
		raw, err := s.getTMDBJSON(ctx, fmt.Sprintf("/movie/%d/credits", j.TMDBID), nil, tmdbLangChinese)
		if err != nil {
			return err
		}
		if _, ok := raw["cast"].([]any); !ok {
			return errors.New("演员列表无效")
		}
		ids := []uuid.UUID{}
		for _, member := range extractTMDBCastMembers(raw) {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			actor, e := s.upsertTMDBActorProfile(ctx, member)
			if e != nil {
				return e
			}
			if actor.ID != uuid.Nil {
				ids = append(ids, actor.ID)
			}
		}
		return r.FinishMovieJob(ctx, j, "", ids)
	case "poster", "backdrop":
		path, err := s.movieArtwork(ctx, j)
		if err != nil {
			return err
		}
		err = r.FinishMovieJob(ctx, j, path, nil)
		if errors.Is(err, pgx.ErrNoRows) {
			if e := os.Remove(path); e != nil && !os.IsNotExist(e) {
				return errors.Join(err, e)
			}
		}
		return err
	default:
		return errors.New("无法识别电影任务")
	}
}

func (s *ScraperService) movieArtwork(ctx context.Context, j models.MovieJob) (string, error) {
	if strings.TrimSpace(j.Input) == "" {
		return "", errors.New("图片地址为空")
	}
	return s.downloadTMDBImageFile(ctx, j.Input, j.VideoID, j.Kind+"-"+j.ID.String()+".jpg")
}
