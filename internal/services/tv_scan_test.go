package services

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"video-server/internal/cloud"
	"video-server/internal/repository"
)

type tvMockDrive struct {
	change bool
	calls  int
}

func (d *tvMockDrive) BrowseAccount(_ context.Context, _ uuid.UUID, dir, q string, page int, account string, others bool) (cloud.Page, error) {
	d.calls++
	p := cloud.Page{Total: 51}
	if d.change && d.calls > 2 {
		p.Total = 52
	}
	for i := (page - 1) * 50; i < min(page*50, p.Total); i++ {
		p.Items = append(p.Items, cloud.DriveFile{Account: account, ID: fmt.Sprint(i + 100), Parent: dir, Name: fmt.Sprintf("EP%02d.mkv", i+1), Pick: "private", SeenAt: time.Now(), Folder: dir == "1"})
	}
	return p, nil
}

func TestTVScanPages(t *testing.T) {
	job := repository.TVScan{Directory: "1", Account: "115", Root: true}
	progress := func(int) error { return nil }
	folders, _, e := ReadTVDirectory(context.Background(), &tvMockDrive{}, job, progress)
	if e != nil || len(folders) != 51 {
		t.Fatalf("跨页总目录 %v %d", e, len(folders))
	}
	job.Root = false
	job.Directory = "2"
	_, files, e := ReadTVDirectory(context.Background(), &tvMockDrive{}, job, progress)
	if e != nil || len(files) != 51 {
		t.Fatalf("跨页 %v %d", e, len(files))
	}
	if _, _, e = ReadTVDirectory(context.Background(), &tvMockDrive{change: true}, job, progress); e == nil {
		t.Fatal("读取期间变化未拦截")
	}
}
