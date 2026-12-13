package repository

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestCloudDownloadRetryAndReopen(t *testing.T) {
	dsn := os.Getenv("CLOUD_INGEST_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("设置 CLOUD_INGEST_TEST_DATABASE_URL 后验证云下载重试和补下载")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxConns = 1
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `
CREATE TEMP TABLE cloud_download_tasks (
 id bigint PRIMARY KEY, ingest_batch_id uuid DEFAULT gen_random_uuid(), status text, retry_count int DEFAULT 0, blocked_reason text, error_message text,
 progress_percent double precision DEFAULT 100, progress_updated_at timestamptz DEFAULT now(), cloud_status text DEFAULT 'finished',
 local_path text, local_file_deleted_at timestamptz DEFAULT now(), local_file_deleted_by uuid DEFAULT gen_random_uuid(),
 download_triggered_at timestamptz DEFAULT now()-interval '1 hour', finished_at timestamptz, updated_at timestamptz
);
CREATE TEMP TABLE cloud_download_imports(id bigserial, task_id bigint, status text, started_at timestamptz, created_at timestamptz);
CREATE TEMP TABLE drama_import_batches(cloud_task_id bigint, status text);
CREATE TEMP TABLE cloud_download_file_deletions(task_id bigint, status text);
INSERT INTO cloud_download_tasks(id,status) SELECT id,'completed' FROM generate_series(1,9) id;
INSERT INTO cloud_download_imports(task_id,status) VALUES(1,'failed'), (2,'imported'), (3,'queued'), (4,'skipped_existing');
INSERT INTO drama_import_batches VALUES(5,'importing'), (8,'completed'), (9,'partial');
INSERT INTO cloud_download_file_deletions VALUES(6,'deleting');
UPDATE cloud_download_tasks SET status='failed' WHERE id=7;`)
	if err != nil {
		t.Fatal(err)
	}
	repo := NewCloudDownloadRepository(pool)
	for _, tc := range []struct {
		id  int64
		won bool
	}{{1, true}, {1, false}, {2, true}, {3, false}, {4, true}, {5, false}, {6, false}, {7, false}, {8, true}, {9, false}} {
		if won, err := repo.ReopenDownload(ctx, tc.id, 0); err != nil || won != tc.won {
			t.Fatalf("reopen %d: won=%v err=%v", tc.id, won, err)
		}
	}
	var ok bool
	if err := pool.QueryRow(ctx, `SELECT retry_count=1 AND status='pending' AND progress_percent IS NULL AND progress_updated_at IS NULL AND cloud_status IS NULL AND download_triggered_at IS NULL AND local_file_deleted_at IS NOT NULL FROM cloud_download_tasks WHERE id=1`).Scan(&ok); err != nil || !ok {
		t.Fatalf("reopen state: %v %v", ok, err)
	}
	if err := repo.SetLocalPath(ctx, 1, "movie.zip"); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT status='completed' AND local_file_deleted_at IS NULL AND local_file_deleted_by IS NULL FROM cloud_download_tasks WHERE id=1`).Scan(&ok); err != nil || !ok {
		t.Fatalf("completion: %v %v", ok, err)
	}
	batches := NewCloudIngestBatchRepository(pool)
	for _, id := range []int64{2, 4, 8} {
		if err := repo.SetLocalPath(ctx, id, "restored.zip"); err != nil {
			t.Fatal(err)
		}
		imported, err := batches.HasImportedTask(ctx, id)
		if err != nil || !imported {
			t.Fatalf("task %d lost import after restore: %v", id, err)
		}
	}
	if imported, err := batches.HasImportedTask(ctx, 1); err != nil || imported {
		t.Fatalf("failed import must remain retryable: %v", err)
	}
	if ids, err := batches.ListAwaitingAutoImport(ctx, 10); err != nil || len(ids) != 0 {
		t.Fatalf("restored tasks scheduled for import: %v %v", ids, err)
	}
	if won, err := repo.BumpRetry(ctx, 7); err != nil || !won {
		t.Fatalf("retry: %v %v", won, err)
	}
	var previous time.Time
	if err := pool.QueryRow(ctx, `UPDATE cloud_download_tasks SET status='ready' WHERE id=7 RETURNING download_triggered_at`).Scan(&previous); err != nil {
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		if won, err := repo.ClaimDownloadTrigger(ctx, 7, &previous); err != nil || won != want {
			t.Fatalf("claim: won=%v err=%v", won, err)
		}
	}
}
