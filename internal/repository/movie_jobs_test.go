package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

func TestMovieJobsCloudPlayback(t *testing.T) {
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	ctx := context.Background()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	file := cloud.DriveFile{Account: "123", ID: "987654321", Pick: "test", Name: "英雄.2002.mkv", Size: 1234}
	in := CloudVideoInput{Type: "movie", Actors: []string{"手工演员"}}
	id, _, err := r.AddCloudVideo(ctx, nil, file, in, 0)
	check(err)
	_, dup, err := r.AddCloudVideo(ctx, nil, file, in, 0)
	check(err)
	if !dup {
		t.Fatal("重复云文件")
	}
	job, err := r.ClaimMovieJob(ctx, "match")
	check(err)
	if job.Input != file.Name || job.VideoID != id {
		t.Fatal(job)
	}
	check(r.FailMovieJob(ctx, job.ID, true, "同名"))
	list, err := r.MovieReviews(ctx)
	check(err)
	if len(list) != 1 || list[0].State != "review" {
		t.Fatal(list)
	}
	check(r.RetryMovieJob(ctx, job.ID))
	next, err := r.ClaimMovieJob(ctx, "match")
	check(err)
	u := models.MovieUpdate{VideoID: id, JobID: next.ID, TMDBID: 1, Title: "电影一", Poster: "/1.jpg", Backdrop: "/2.jpg", Metadata: map[string]any{"tmdb": map[string]any{}}}
	check(r.SaveMovie(ctx, u))
	old, err := r.ClaimMovieJob(ctx, "poster")
	check(err)
	actors, err := r.ClaimMovieJob(ctx, "actors")
	check(err)
	var actor uuid.UUID
	check(pool.QueryRow(ctx, `INSERT INTO actors(name,normalized_name,source) VALUES('旧演员','旧演员','scrape_tmdb') RETURNING id`).Scan(&actor))
	manual, err := r.ListVideoActors(ctx, id)
	check(err)
	check(r.FinishMovieJob(ctx, actors, "", []uuid.UUID{manual[0].ID, actor}))
	u.JobID = uuid.Nil
	u.TMDBID = 2
	u.Title = "电影二"
	check(r.SaveMovie(ctx, u))
	if err = r.FinishMovieJob(ctx, old, "失效", nil); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal(err)
	}
	bg, err := r.ClaimMovieJob(ctx, "backdrop")
	check(err)
	check(r.FinishMovieJob(ctx, bg, "/videos/backdrop.jpg", nil))
	rows, err := r.ListVideoActors(ctx, id)
	check(err)
	if len(rows) != 1 || rows[0].ID != manual[0].ID {
		t.Fatal(rows)
	}
	src, err := r.CloudSource(ctx, id)
	check(err)
	var intact bool
	check(pool.QueryRow(ctx, `SELECT status='ready' AND title='电影二' AND thumbnail_path='' AND metadata->>'source'='cloud_drive' AND metadata#>>'{tmdb,backdrop_path}'='/videos/backdrop.jpg' FROM videos WHERE id=$1`, id).Scan(&intact))
	if src.ID != file.ID || !intact {
		t.Fatal(src, intact)
	}
}

func TestMovieRecoveryAndNetworkSettings(t *testing.T) {
	pool := cloudVideoTestPool(t)
	r := NewVideoRepository(pool)
	ctx := context.Background()
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	p, e := r.TMDBPolicy(ctx)
	check(e)
	if p.Mode != "inherit" {
		t.Fatal(p)
	}
	check(r.SetTMDBPolicy(ctx, models.AVSitePolicy{Mode: "proxy", Proxy: "http://127.0.0.1:15732"}))
	p, e = r.TMDBPolicy(ctx)
	check(e)
	if p.Mode != "proxy" || p.Proxy != "http://127.0.0.1:15732" {
		t.Fatal(p)
	}
	file := cloud.DriveFile{Account: "123", ID: "123456789", Pick: "test", Name: "电影.mkv", Size: 1234}
	id, _, e := r.AddCloudVideo(ctx, nil, file, CloudVideoInput{Type: "movie"}, 0)
	check(e)
	_, e = pool.Exec(ctx, "DELETE FROM movie_jobs WHERE video_id=$1", id)
	check(e)
	for _, want := range []int64{1, 0} {
		n, e := r.QueueMissingMovies(ctx)
		check(e)
		if n != want {
			t.Fatal(n)
		}
	}
	first, e := r.ClaimMovieJob(ctx, "match")
	check(e)
	if _, e = r.ClaimMovieJob(ctx, "match"); !errors.Is(e, pgx.ErrNoRows) {
		t.Fatal(e)
	}
	for i := 0; i < 2; i++ {
		_, e = pool.Exec(ctx, "UPDATE movie_jobs SET due_at=now() WHERE video_id=$1", id)
		check(e)
		j, e := r.ClaimMovieJob(ctx, "match")
		check(e)
		if first.ID == j.ID {
			t.Fatal("旧租约仍有效")
		}
		check(r.FailMovieJob(ctx, j.ID, false, "网络错误"))
	}
	rows, e := r.MovieReviews(ctx)
	check(e)
	if len(rows) != 1 || rows[0].State != "failed" {
		t.Fatal(rows)
	}
	check(r.SaveMovie(ctx, models.MovieUpdate{VideoID: id, TMDBID: 2, Title: "人工确认", Metadata: map[string]any{}}))
	check(r.SaveMovie(ctx, models.MovieUpdate{VideoID: id, JobID: first.ID, TMDBID: 1, Title: "迟到的匹配", Metadata: map[string]any{}}))
	v, e := r.GetVideoByID(ctx, id)
	check(e)
	if v.Title != "人工确认" || v.Status != "ready" {
		t.Fatal(v)
	}
}
