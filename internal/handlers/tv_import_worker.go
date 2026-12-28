package handlers

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"video-server/internal/cloud"
	"video-server/internal/repository"
)

// RunTVImports 在启用 115 的服务端串行核对任务，目录扫描交给统一配集队列。
// 任意节点重启后仍可领取过期任务，整个流程没有再次转存或重新发起下载的入口。
func (a *API) RunTVImports(ctx context.Context, logger *slog.Logger) {
	for ctx.Err() == nil {
		if !a.drive.Guard().Wait(ctx) {
			return
		}
		j, err := a.repo.ClaimTVImport(ctx)
		if err != nil {
			if ctx.Err() == nil && !errors.Is(err, pgx.ErrNoRows) {
				logger.Warn("读取电视剧导入队列失败")
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(4 * time.Second):
			}
			continue
		}
		job, cancel := context.WithTimeout(ctx, 5*time.Minute)
		note, recheck := a.checkTVImport(job, j)
		cancel()
		if err := a.repo.FinishTVImport(ctx, j, note, recheck); err != nil && ctx.Err() == nil {
			logger.Warn("记录电视剧导入结果失败", "id", j.ID)
		}
	}
}

func (a *API) checkTVImport(ctx context.Context, j repository.TVImportJob) (string, bool) {
	source := "share"
	var file cloud.DriveFile
	var err error
	if j.TaskID == 0 {
		file, err = a.drive.VerifyTransfer(ctx, j.Account, j.Directory, j.Entry, j.Digest)
		if err != nil {
			return "尚未核实完整转存结果，请检查原账号、权限与独立目录。可稍后重新核对，或从网盘补选。", true
		}
	} else {
		source = "magnet"
		t, loadErr := a.driveTasks.GetByID(ctx, j.TaskID)
		if loadErr != nil {
			return "暂时无法读取云下载任务，请稍后再试", true
		}
		file, err = tvMagnetResult(t, j.Account)
		if err != nil {
			return err.Error(), false
		}
	}
	if !file.Folder {
		if err := a.drive.InspectVideo(ctx, &file); err != nil {
			return "核对文件失败，请检查 115 登录账号后重试或从网盘补选", false
		}
	}
	if err := a.appendTVImport(ctx, j.Owner, j.Batch, source, file); err != nil {
		return "未能加入配集，请核对原账号和当前批次后重扫", false
	}
	return "", false
}
