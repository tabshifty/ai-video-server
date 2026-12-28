package services

import (
	"context"
	"errors"
	"log/slog"
	"regexp"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/models"
	"video-server/internal/repository"
)

type magnetBrowser interface {
	BrowseAccount(context.Context, uuid.UUID, string, string, int, string, bool) (cloud.Page, error)
}

type magnetDrive interface {
	magnetBrowser
	InspectVideo(context.Context, *cloud.DriveFile) error
}

var magnetExtra = regexp.MustCompile(`(?i)(^|[^a-z0-9])(sample|trailer|preview|advert|ads?)([0-9]*[^a-z0-9]|$)|样片|预告|广告|试看|花絮`)

// scanMagnet 仅遍历任务自身目录。超过限额或中途失败时丢弃整次结果，避免将半份清单误判为单片。
func scanMagnet(ctx context.Context, drive magnetBrowser, t models.CloudDownloadTask) ([]repository.MagnetFile, error) {
	if t.CloudUserID == "" {
		return nil, errors.New("缺少下载账号")
	}
	var files []repository.MagnetFile
	var largest int64
	add := func(f cloud.DriveFile, name string) {
		if f.Size > largest {
			largest = f.Size
		}
		files = append(files, repository.MagnetFile{Path: name, Size: f.Size, File: f, Suspect: magnetExtra.MatchString(name)})
	}
	if t.CloudFileCategory == 1 {
		f := cloud.DriveFile{Account: t.CloudUserID, ID: t.CloudFileID, Pick: t.PickCode, Name: t.DeclaredName, SeenAt: time.Now()}
		if t.DeclaredSize != nil {
			f.Size = *t.DeclaredSize
		}
		if f.Valid() {
			add(f, f.Name)
		} else if f.Name == "" || f.VideoName() {
			return nil, errors.New("115 未返回完整视频标识，请从网盘手动选择")
		}
		return files, nil
	}
	if !cloud.ValidFolderID(t.CloudFileID) || t.CloudFileID == "0" || t.CloudFileID == t.CloudParentID || t.CloudFileID == t.Target.ID {
		return nil, errors.New("无法确定下载结果目录，请从网盘手动选择")
	}
	type folder struct{ id, prefix string }
	queue := []folder{{t.CloudFileID, ""}}
	seen := map[string]bool{t.CloudFileID: true, "0": true, t.CloudParentID: true, t.Target.ID: true}
	ids := map[string]bool{}
	pages := 0
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		total := -1
		for page := 1; ; page++ {
			pages++
			if pages > 200 {
				return nil, errors.New("目录超过 200 页，请从网盘手动选择")
			}
			data, err := drive.BrowseAccount(ctx, uuid.Nil, dir.id, "", page, t.CloudUserID, false)
			if err != nil {
				return nil, errors.New("读取目录失败，请检查 115 登录账号后重试")
			}
			if total != -1 && total != data.Total {
				return nil, errors.New("扫描期间目录发生变化，请重试")
			}
			total = data.Total
			for _, f := range data.Items {
				if f.Folder {
					if seen[f.ID] || !cloud.ValidFolderID(f.ID) {
						return nil, errors.New("目录范围异常，请从网盘手动选择")
					}
					seen[f.ID] = true
					queue = append(queue, folder{f.ID, dir.prefix + f.Name + "/"})
				} else if f.Valid() {
					if f.Account != t.CloudUserID || ids[f.ID] {
						return nil, errors.New("扫描期间文件或账号发生变化，请重试")
					}
					ids[f.ID] = true
					add(f, dir.prefix+f.Name)
					if len(files) > 500 {
						return nil, errors.New("单个任务超过 500 个视频，请从网盘手动选择")
					}
				}
			}
			if page*50 >= data.Total {
				break
			}
		}
	}
	for i, f := range files {
		if f.Size > 0 && f.Size <= 50<<20 && f.Size < largest/10 {
			files[i].Suspect = true
		}
	}
	return files, nil
}

func magnetAutoFiles(mode string, files []repository.MagnetFile) []*repository.MagnetFile {
	if mode != "smart" && mode != "all" {
		return nil
	}
	var plan []*repository.MagnetFile
	for i := range files {
		if !files[i].Suspect {
			plan = append(plan, &files[i])
		}
	}
	if mode == "smart" && len(plan) != 1 {
		return nil
	}
	return plan
}

// ImportMagnetFile 手动选择和自动入库走相同的账号、文件身份、关联和回收保护。
func ImportMagnetFile(ctx context.Context, repo *repository.VideoRepository, drive magnetDrive, owner *uuid.UUID, f *cloud.DriveFile, b models.CloudIngestBatch) (uuid.UUID, bool, error) {
	if !f.Valid() {
		return uuid.Nil, false, errors.New("无可用视频标识")
	}
	if err := drive.InspectVideo(ctx, f); err != nil {
		return uuid.Nil, false, err
	}
	rows, err := repo.CloudVideoEntries(ctx, []cloud.DriveFile{*f})
	if err != nil {
		return uuid.Nil, false, err
	}
	if rows[0].Link != nil {
		return rows[0].Link.VideoID, true, nil
	}
	return repo.PublishMagnet(ctx, owner, *f, b)
}

func processMagnetScan(ctx context.Context, repo *repository.VideoRepository, tasks *repository.CloudDownloadRepository, drive magnetDrive, id int64) ([]repository.MagnetFile, string) {
	t, err := tasks.GetByID(ctx, id)
	if err != nil || t.IngestBatchID == nil || !t.CloudOnly || t.Protocol != "magnet" || t.MagnetState != "scanning" || t.Status != models.CloudDownloadCompleted {
		return nil, "下载任务已变化"
	}
	b, err := repo.MagnetPreset(ctx, *t.IngestBatchID)
	if err != nil {
		return nil, "读取批次失败，请重试"
	}
	files, err := scanMagnet(ctx, drive, t)
	if err != nil {
		return nil, err.Error()
	}
	auto := magnetAutoFiles(b.MagnetMode, files)
	if t.CloudFileCategory == 1 && len(files) == 1 && len(auto) == 0 {
		if err = drive.InspectVideo(ctx, &files[0].File); err != nil {
			return nil, "核验单个视频失败，请检查 115 账号后重试"
		}
	}
	note := ""
	for _, item := range auto {
		if _, _, err = ImportMagnetFile(ctx, repo, drive, t.CreatedBy, &item.File, b); err != nil {
			note = "有视频未能自动关联，请重试或手动选择"
			if ctx.Err() != nil {
				break
			}
		}
	}
	return files, note
}

// RunMagnetScans 按数据库租约串行处理，关闭管理端或重启 worker 后仍可继续。
func RunMagnetScans(ctx context.Context, repo *repository.VideoRepository, tasks *repository.CloudDownloadRepository, drive *cloud.Drive, logger *slog.Logger) {
	for ctx.Err() == nil {
		if !drive.Guard().Wait(ctx) {
			return
		}
		id, lease, err := repo.ClaimMagnetScan(ctx)
		if err != nil {
			if !errors.Is(err, pgx.ErrNoRows) && ctx.Err() == nil {
				logger.Warn("读取磁力链扫描队列失败", "error", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(4 * time.Second):
			}
			continue
		}
		job, cancel := context.WithTimeout(ctx, 5*time.Minute)
		files, note := processMagnetScan(job, repo, tasks, drive, id)
		cancel()
		if err := repo.FinishMagnetScan(ctx, id, lease, files, note); err != nil {
			logger.Warn("记录磁力链扫描结果失败", "task_id", id, "error", err)
		}
	}
}
