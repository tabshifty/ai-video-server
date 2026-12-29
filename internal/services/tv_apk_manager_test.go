package services

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"video-server/internal/models"
	"video-server/internal/repository"
)

// 构造只含版本信息和可选 ABI 的小型 APK，走真实的上传、清单解析和落盘路径。
func testAPK(t *testing.T, client string, code int, abi string) *multipart.FileHeader {
	t.Helper()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	le := binary.LittleEndian
	fields := []string{"manifest", "package", "versionCode", "versionName",
		models.AppPackageNameForClientType(client), strconv.Itoa(code), fmt.Sprintf("1.0.%d", code)}
	pool := make([]byte, 28+4*len(fields))
	le.PutUint16(pool, 1)
	le.PutUint16(pool[2:], 28)
	le.PutUint32(pool[8:], uint32(len(fields)))
	le.PutUint32(pool[16:], 0x100)
	start := len(pool)
	le.PutUint32(pool[20:], uint32(start))
	for i, field := range fields {
		le.PutUint32(pool[28+4*i:], uint32(len(pool)-start))
		pool = append(pool, byte(len(field)), byte(len(field)))
		pool = append(pool, field...)
		pool = append(pool, 0)
	}
	le.PutUint32(pool[4:], uint32(len(pool)))
	tag := make([]byte, 36+3*20)
	le.PutUint16(tag, axmlChunkStartTag)
	le.PutUint16(tag[2:], 16)
	le.PutUint32(tag[4:], uint32(len(tag)))
	le.PutUint16(tag[24:], 20)
	le.PutUint16(tag[26:], 20)
	le.PutUint16(tag[28:], 3)
	for i := 0; i < 3; i++ {
		attr := tag[36+20*i:]
		le.PutUint32(attr[4:], uint32(i+1))
		le.PutUint32(attr[8:], uint32(i+4))
		le.PutUint16(attr[12:], 8)
		attr[15] = axmlTypeString
	}
	manifest := append([]byte{3, 0, 8, 0, 0, 0, 0, 0}, pool...)
	manifest = append(manifest, tag...)
	le.PutUint32(manifest[4:], uint32(len(manifest)))

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("file", "release.apk")
	check(err)
	w := zip.NewWriter(file)
	xml, err := w.Create("AndroidManifest.xml")
	check(err)
	_, err = xml.Write(manifest)
	check(err)
	if abi != models.AppAPKSlotSingle {
		_, err = w.Create("lib/" + abi + "/libtest.so")
		check(err)
	}
	check(w.Close())
	check(form.Close())
	req := httptest.NewRequest("POST", "/", &body)
	req.Header.Set("Content-Type", form.FormDataContentType())
	f, header, err := req.FormFile("file")
	check(err)
	check(f.Close())
	return header
}

func testAPKService(t *testing.T) (*TVAPKService, *pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("TV_APK_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("设置 TV_APK_TEST_DATABASE_URL 后验证 PostgreSQL 安装包保留规则")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	schema := "apk_test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	db, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	if _, err := db.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	if _, err := db.Exec(ctx, "CREATE TABLE users (id uuid PRIMARY KEY, username text)"); err != nil {
		t.Fatal(err)
	}
	for _, migration := range []string{"0023_tv_apk_distribution", "0024_app_apk_distribution_client_type", "0091_app_apk_cleanup"} {
		sql, err := os.ReadFile("../../migrations/" + migration + ".up.sql")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	return NewTVAPKService(repository.NewVideoRepository(db), t.TempDir(), t.TempDir()), db
}

func TestTVAPKRetention(t *testing.T) {
	const tv, phone = models.AppClientTypeAndroidTV, models.AppClientTypeAndroidPhone
	const arm, arm64, single = models.TVABIArmV7, models.TVABIArm64, models.AppAPKSlotSingle
	ctx := context.Background()
	svc, db := testAPKService(t)
	upload := func(t *testing.T, client string, code int, slot string, replace bool) models.TVAppReleaseABIInfo {
		t.Helper()
		_, apk, err := svc.UploadAPK(ctx, testAPK(t, client, code, slot), client, nil, "admin", replace)
		if err != nil {
			t.Fatal(err)
		}
		return apk
	}
	checkFile := func(t *testing.T, apk models.TVAppReleaseABIInfo, exists bool) {
		t.Helper()
		if _, err := os.Stat(apk.StoredPath); (exists && err != nil) || (!exists && !errors.Is(err, os.ErrNotExist)) {
			t.Errorf("文件 %s 预期存在=%t，实际错误 %v", apk.StoredPath, exists, err)
		}
	}
	checkVersions := func(t *testing.T, client string, want ...int64) {
		t.Helper()
		items, total, err := svc.AdminList(ctx, models.AdminTvAppReleaseFilter{ClientType: client})
		var got []int64
		for _, item := range items {
			got = append(got, item.VersionCode)
		}
		if err != nil || total != len(want) || !slices.Equal(got, want) {
			t.Errorf("%s 版本 %v，总数 %d，预期 %v，错误 %v", client, got, total, want, err)
		}
	}
	old := upload(t, tv, 9, arm, false)
	second := upload(t, tv, 9, arm64, false)
	other := upload(t, phone, 9, single, false)
	if _, err := svc.Publish(ctx, old.ReleaseID, models.AdminTvAppReleasePublishInput{}); err != nil {
		t.Fatal(err)
	}
	mid := upload(t, tv, 10, arm, false)
	if _, err := svc.Publish(ctx, mid.ReleaseID, models.AdminTvAppReleasePublishInput{}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Offline(ctx, mid.ReleaseID); err != nil {
		t.Fatal(err)
	}
	latest := upload(t, tv, 12, arm64, false)
	checkVersions(t, tv, 12, 10, 9)
	if _, err := svc.Publish(ctx, latest.ReleaseID, models.AdminTvAppReleasePublishInput{}); err != nil {
		t.Fatal(err)
	}
	t.Run("拒绝重复包不破坏原件", func(t *testing.T) {
		for _, replace := range []bool{false, true} {
			if _, _, err := svc.UploadAPK(ctx, testAPK(t, tv, 9, arm), tv, nil, "admin", replace); err == nil {
				t.Fatal("不能覆盖在线包")
			}
			checkFile(t, old, true)
		}
	})
	t.Run("同版补包和替换", func(t *testing.T) {
		added := upload(t, tv, 12, arm, false)
		detail, err := svc.AdminDetail(ctx, added.ReleaseID)
		if err != nil || detail.PublishStatus != models.TVReleaseStatusPublishedComplete || len(detail.ABIItems) != 2 {
			t.Errorf("补齐 ABI 后应进入已发布完整态，状态 %s，错误 %v", detail.PublishStatus, err)
		}
		replacement := upload(t, tv, 10, arm, true)
		checkFile(t, mid, false)
		checkFile(t, replacement, true)
		checkFile(t, latest, true)
		checkFile(t, second, true)
	})
	t.Run("新包入库中途失败时回滚淘汰和清理记录", func(t *testing.T) {
		if _, err := db.Exec(ctx, `ALTER TABLE tv_app_release_apks ADD CONSTRAINT test_failure CHECK (file_name <> 'blocked.apk')`); err != nil {
			t.Fatal(err)
		}
		header := testAPK(t, tv, 13, arm)
		header.Filename = "blocked.apk"
		if _, _, err := svc.UploadAPK(ctx, header, tv, nil, "admin", false); err == nil || !strings.Contains(err.Error(), "test_failure") {
			t.Fatalf("未触发预期的数据库约束 %v", err)
		}
		checkVersions(t, tv, 12, 10, 9)
		checkFile(t, old, true)
		checkFile(t, second, true)
		var pending int
		if err := db.QueryRow(ctx, "SELECT count(*) FROM app_apk_cleanup").Scan(&pending); err != nil || pending != 0 {
			t.Fatalf("回滚后仍存在 %d 个待删除文件 %v", pending, err)
		}
		if files, err := filepath.Glob(filepath.Join(svc.storage, "app-apks", "android-tv", "13", "*.apk")); err != nil || len(files) != 0 {
			t.Errorf("失败上传残留文件 %v %v", files, err)
		}
	})
	t.Run("乱序上传按版本保留并删除两个架构", func(t *testing.T) {
		upload(t, tv, 11, arm, false)
		checkVersions(t, tv, 12, 11, 10)
		checkVersions(t, phone, 9)
		checkFile(t, old, false)
		checkFile(t, second, false)
		checkFile(t, other, true)
		family, err := svc.FamilyReleases(ctx, tv)
		if err != nil || len(family) != 1 || family[0].VersionCode != 12 || !family[0].LatestRecommended {
			t.Errorf("家庭推荐版本错误 %+v %v", family, err)
		}
		if _, _, err := svc.UploadAPK(ctx, testAPK(t, tv, 8, arm), tv, nil, "admin", false); err == nil {
			t.Error("已超出保留范围的旧版本应明确拒绝")
		}
		checkVersions(t, tv, 12, 11, 10)
	})
	t.Run("手机清理历史超额版本且失败不触发", func(t *testing.T) {
		if _, err := db.Exec(ctx, `
INSERT INTO tv_app_releases (client_type,package_name,version_code,version_name)
SELECT 'android_phone','com.chee.videos',n,'1.0.'||n FROM generate_series(10,13) n`); err != nil {
			t.Fatal(err)
		}
		if _, _, err := svc.UploadAPK(ctx, testAPK(t, phone, 9, single), phone, nil, "admin", false); err == nil {
			t.Fatal("不应接受重复包")
		}
		checkVersions(t, phone, 13, 12, 11, 10, 9)
		checkFile(t, other, true)
		newest := upload(t, phone, 14, single, false)
		checkVersions(t, phone, 14, 13, 12)
		checkFile(t, latest, true)
		checkFile(t, other, false)
		checkFile(t, newest, true)
	})
	t.Run("并发上传仅保留三版", func(t *testing.T) {
		var group sync.WaitGroup
		for _, n := range []int{15, 16, 17, 18, 19, 20} {
			header := testAPK(t, phone, n, single)
			group.Add(1)
			go func() {
				defer group.Done()
				_, _, err := svc.UploadAPK(ctx, header, phone, nil, "admin", false)
				var domain *models.TVAPKDomainError
				if err != nil && (!errors.As(err, &domain) || domain.Code != models.TVAPKErrorInvalidVersion) {
					t.Error(err)
				}
			}()
		}
		group.Wait()
		checkVersions(t, phone, 20, 19, 18)
		files, err := filepath.Glob(filepath.Join(svc.storage, "app-apks", "android-phone", "*", "*.apk"))
		if err != nil || len(files) != 3 {
			t.Errorf("预期手机端只剩 3 个文件，得到 %v %v", files, err)
		}
	})
}

func TestTVAPKUniquePaths(t *testing.T) {
	meta := models.TVAppAPKParsedMetadata{ClientType: models.AppClientTypeAndroidTV, VersionCode: 9, VersionName: "1.0.9", ABI: models.TVABIArm64}
	first := buildStoredTVAPKFileName(meta)
	if first == buildStoredTVAPKFileName(meta) {
		t.Fatal("每次上传必须使用独立路径，防止拒绝重复上传时误删原包")
	}
}

func TestTVAPKCleanupRetry(t *testing.T) {
	svc, db := testAPKService(t)
	ctx := context.Background()
	const tv = models.AppClientTypeAndroidTV
	upload := func(code int) models.TVAppReleaseABIInfo {
		t.Helper()
		_, apk, err := svc.UploadAPK(ctx, testAPK(t, tv, code, models.TVABIArm64), tv, nil, "admin", false)
		if err != nil {
			t.Fatal(err)
		}
		return apk
	}
	old := upload(1)
	active := upload(2)
	upload(3)
	// 用同名目录模拟无法回收的文件，在后续上传前恢复。
	if err := os.Remove(old.StoredPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(old.StoredPath, 0o700); err != nil {
		t.Fatal(err)
	}
	upload(4)
	files, err := svc.repo.PendingAppAPKFiles(ctx, tv)
	if err != nil || len(files) != 1 || files[0].StoredPath != old.StoredPath {
		t.Fatalf("删除失败后应保留待办 %+v %v", files, err)
	}
	if err := os.Remove(old.StoredPath); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old.StoredPath, []byte("apk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(ctx, "INSERT INTO app_apk_cleanup VALUES ($1,2,$2)", tv, active.StoredPath); err != nil {
		t.Fatal(err)
	}
	if _, _, err := svc.UploadAPK(ctx, testAPK(t, tv, 4, models.TVABIArmV7), tv, nil, "admin", false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old.StoredPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("未重试旧文件 %v", err)
	}
	if _, err := os.Stat(active.StoredPath); err != nil {
		t.Fatalf("误删仍有引用的文件 %v", err)
	}
	if err := svc.DeleteDraft(ctx, active.ReleaseID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(active.StoredPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("未回收草稿 %v", err)
	}
	var pending int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM app_apk_cleanup").Scan(&pending); err != nil || pending != 0 {
		t.Errorf("清理成功后仍有 %d 条待办 %v", pending, err)
	}
}

func TestTVAPKCleanupBoundary(t *testing.T) {
	const tv, phone = models.AppClientTypeAndroidTV, models.AppClientTypeAndroidPhone
	for _, tc := range []struct {
		client, rel string
		allow       bool
	}{
		{tv, "tv-app/9/tv-app-v9-1.0.9-arm64-v8a.apk", true},
		{tv, "app-apks/android-tv/9/test.apk", true},
		{phone, "app-apks/android-phone/9/test.apk", true},
		{phone, "tv-app/9/test.apk", false},
		{tv, "app-apks/android-phone/9/test.apk", false},
		{tv, "app-apks/android-tv/10/test.apk", false},
		{tv, "app-apks/android-tv/9/notes.txt", false},
		{tv, "other/test.apk", false},
		{tv, "app-apks/android-tv/9/symlink.apk", false},
	} {
		t.Run(tc.client+"/"+tc.rel, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, tc.rel)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if strings.HasSuffix(tc.rel, "symlink.apk") {
				if err := os.Symlink(t.TempDir(), path); err != nil {
					t.Fatal(err)
				}
			} else if err := os.WriteFile(path, []byte("apk"), 0o600); err != nil {
				t.Fatal(err)
			}
			file := models.AppAPKCleanupFile{VersionCode: 9, StoredPath: path}
			if err := removeAppAPK(root, tc.client, file); (err == nil) != tc.allow {
				t.Fatalf("允许删除=%t，错误 %v", tc.allow, err)
			}
			if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) != tc.allow {
				t.Errorf("删除结果不符 %v", err)
			}
			if tc.allow {
				if err := removeAppAPK(root, tc.client, file); err != nil {
					t.Errorf("已清理的文件必须可重复确认 %v", err)
				}
			}
		})
	}
}
