package services

import (
	"context"
	"errors"
	"sync"

	"video-server/internal/cloud"
	"video-server/internal/models"
)

const ltxParent = "云盘链接"
const ltxDaily = "daily-ltx"
const ltxPath = ltxParent + "/" + ltxDaily

type ltxFolders interface {
	ltxInspector
	Folders(context.Context, string, string, int) (cloud.Page, error)
	CreateFolder(context.Context, string, string, string) (cloud.DriveFile, error)
}
type ltxInspector interface {
	InspectItem(context.Context, string, string) (cloud.DriveFile, error)
}

var ltxCreateMu sync.Mutex

// ResolveLTXTarget 在登录账号的根目录逐级定位，创建时仍然以重新读取的唯一结果为准。
func ResolveLTXTarget(ctx context.Context, drive *cloud.Drive, account string, create bool) (models.CloudTarget, error) {
	if drive == nil {
		return models.CloudTarget{}, errors.New("请启用 115 网盘")
	}
	return resolveLTXTarget(ctx, drive, account, create)
}

func resolveLTXTarget(ctx context.Context, d ltxFolders, account string, create bool) (models.CloudTarget, error) {
	t := models.CloudTarget{Path: ltxPath, Account: account}
	if create && (!cloud.ValidFolderID(account) || account == "0") {
		return t, errors.New("请先确认 115 账号")
	}
	if create {
		if !ltxCreateMu.TryLock() {
			return t, errors.New("正在核对新建结果，请稍后刷新")
		}
		defer ltxCreateMu.Unlock()
	}
	dir := "0"
	for _, name := range []string{ltxParent, ltxDaily} {
		id, err := ltxFolder(ctx, d, &t, dir, name)
		if err != nil {
			return t, err
		}
		if id == "" && create {
			if name == ltxDaily {
				if err = checkLTXParent(ctx, d, t.Account, dir); err != nil {
					return t, err
				}
			}
			// 写入失败或超时也只复查，不在同次操作中再次创建。
			created, writeErr := d.CreateFolder(ctx, t.Account, dir, name)
			id, err = ltxFolder(ctx, d, &t, dir, name)
			if err != nil || id == "" || writeErr == nil && id != created.ID {
				return t, errors.New("无法确认新建的 115 目录，请刷新后核对")
			}
		}
		if id == "" {
			return t, nil
		}
		dir = id
	}
	t.ID = dir
	return t, nil
}

func ltxFolder(ctx context.Context, d ltxFolders, t *models.CloudTarget, dir, name string) (string, error) {
	var found string
	seen := map[string]bool{}
	total := -1
	for page := 1; page <= 200; page++ {
		list, err := d.Folders(ctx, dir, t.Account, page)
		if err != nil || !cloud.ValidFolderID(list.Account) || list.Account == "0" || t.Account != "" && list.Account != t.Account {
			return "", errors.New("无法确认 115 目录或当前登录账号")
		}
		t.Account = list.Account
		if total >= 0 && total != list.Total || list.Total < 0 || len(list.Items) != min(50, list.Total-(page-1)*50) {
			return "", errors.New("115 目录分页不完整，请重试")
		}
		total = list.Total
		for _, f := range list.Items {
			if !f.Folder || !cloud.ValidFolderID(f.ID) || f.ID == "0" || f.ID == dir || seen[f.ID] || f.Account != t.Account {
				return "", errors.New("115 目录发生变化，请重试")
			}
			seen[f.ID] = true
			if f.Name == name {
				if found != "" {
					return "", errors.New("检测到多个同名目录，请先在 115 整理后再核对")
				}
				found = f.ID
			}
		}
		if len(seen) == total {
			return found, nil
		}
	}
	return "", errors.New("115 目录分页过多，请整理后重试")
}

// CheckLTXTarget 以 115 当前的父子关系校验两级目录，防止换号、移走或同名替换。
func CheckLTXTarget(ctx context.Context, drive *cloud.Drive, target models.CloudTarget) error {
	if drive == nil {
		return errors.New("请启用 115 网盘")
	}
	return checkLTXTarget(ctx, drive, target)
}

func checkLTXTarget(ctx context.Context, drive ltxInspector, t models.CloudTarget) error {
	if !ValidCloudTarget(t) || t.Path != ltxPath || t.ID == "0" {
		return errors.New("请先核对 115 云盘链接/daily-ltx 目录")
	}
	daily, err := drive.InspectItem(ctx, t.Account, t.ID)
	if err != nil || !daily.Folder || daily.Name != ltxDaily || daily.Parent == "0" || daily.Account != t.Account || daily.ID != t.ID {
		return errors.New("115 专用目录或账号已变化，请重新核对")
	}
	return checkLTXParent(ctx, drive, t.Account, daily.Parent)
}

func checkLTXParent(ctx context.Context, drive ltxInspector, account, id string) error {
	parent, err := drive.InspectItem(ctx, account, id)
	if err != nil || !parent.Folder || parent.Name != ltxParent || parent.Parent != "0" || parent.Account != account || parent.ID != id {
		return errors.New("115 专用目录的上级路径已变化，请重新核对")
	}
	return nil
}
