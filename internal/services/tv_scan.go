package services

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/repository"
)

type TVDirectoryReader interface {
	BrowseAccount(context.Context, uuid.UUID, string, string, int, string, bool) (cloud.Page, error)
}

var errTVScan = errors.New("目录范围或分页已变化，请重新扫描")

// ReadTVDirectory 总目录的一级子目录各自成为独立任务，单剧扫描只交付两次遍历一致的结果。
func ReadTVDirectory(ctx context.Context, d TVDirectoryReader, j repository.TVScan, progress func(int) error) ([]cloud.DriveFile, []repository.TVFile, error) {
	type folder struct {
		id, path string
		depth    int
	}
	var folders []cloud.DriveFile
	var files []repository.TVFile
	var before []string
	subs := map[string][]cloud.DriveFile{}
	parents := map[string]string{}
	for pass := 0; pass < 2; pass++ {
		queue := []folder{{j.Directory, j.Name, 0}}
		seen := map[string]bool{j.Directory: true}
		stamp := []string{}
		pages := 0
		for len(queue) > 0 {
			dir := queue[0]
			queue = queue[1:]
			total := -1
			for page := 1; ; page++ {
				if err := ctx.Err(); err != nil {
					return nil, nil, err
				}
				pages++
				if pages > 2000 || dir.depth > 16 {
					return nil, nil, errors.New("目录过大，请改选更小的剧或季目录")
				}
				p, e := d.BrowseAccount(ctx, uuid.Nil, dir.id, "", page, j.Account, true)
				if e != nil {
					return nil, nil, errors.New("无法完整读取，请检查 115 账号、目录权限或分页变化")
				}
				if total < 0 {
					total = p.Total
				}
				if total < 0 || p.Total != total || len(p.Items) != min(50, total-50*(page-1)) {
					return nil, nil, errTVScan
				}
				for _, f := range p.Items {
					if f.Account != j.Account || seen[f.ID] || f.ID == "" || f.ID == "0" || (!f.Folder && f.Parent != dir.id) {
						return nil, nil, errTVScan
					}
					seen[f.ID] = true
					stamp = append(stamp, fmt.Sprintf("%s/%s/%t/%d/%s/%q", dir.id, f.ID, f.Folder, f.Size, f.SHA, f.Name))
					if pass == 0 && f.IsSubtitle() {
						subs[dir.id] = append(subs[dir.id], f)
					}
					if f.Folder {
						if pass == 0 && subtitleFolder(f.Name) {
							parents[f.ID] = dir.id
						}
						if j.Root {
							if pass == 0 {
								folders = append(folders, f)
							}
						} else {
							queue = append(queue, folder{f.ID, strings.TrimPrefix(dir.path+" / "+f.Name, " / "), dir.depth + 1})
						}
					} else if pass == 0 && f.Valid() {
						files = append(files, repository.TVFile{File: f, Path: dir.path})
					}
				}
				if e := progress(len(stamp) + len(before)); e != nil {
					return nil, nil, e
				}
				if 50*page >= total {
					break
				}
			}
		}
		if pass == 0 {
			before = stamp
		} else if !slices.Equal(before, stamp) {
			return nil, nil, errTVScan
		}
	}
	direct := map[string][]cloud.DriveFile{}
	for id, items := range subs {
		direct[id] = append(direct[id], items...)
		if parent, ok := parents[id]; ok {
			direct[parent] = append(direct[parent], items...)
		}
	}
	for i, item := range files {
		files[i].SubtitleNames = []string{}
		for _, sub := range direct[item.File.Parent] {
			if SidecarMatch(item.File.Name, sub.Name) {
				files[i].SubtitleNames = append(files[i].SubtitleNames, sub.Name)
			}
		}
		slices.Sort(files[i].SubtitleNames)
	}
	return folders, files, nil
}
