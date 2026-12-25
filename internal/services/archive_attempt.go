package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"video-server/internal/models"
)

// ErrArchiveExtractRecorded 表示原因已写入批次，重复投递无法解决密码、编码或格式错误。
var ErrArchiveExtractRecorded = errors.New("解压结果已登记")

type ArchiveExtractProgress struct {
	Stage        string    `json:"stage"`
	DoneBytes    int64     `json:"done_bytes"`
	TotalBytes   int64     `json:"total_bytes"`
	DoneEntries  int64     `json:"done_entries"`
	TotalEntries int64     `json:"total_entries"`
	StartedAt    time.Time `json:"started_at"`
}

func (s *ArchiveImportService) enqueueArchiveExtract(ctx context.Context, id uuid.UUID, batch models.ArchiveImportBatch, password, mode string) error {
	if strings.TrimSpace(mode) == "" {
		mode = batch.EncodingRequestedMode
	}
	attempt := uuid.New()
	tag, err := s.db.Exec(ctx, `UPDATE archive_import_batches SET status='extracting', extract_attempt=$2,
 extract_recoveries=0,extract_has_password=$3, encoding_requested_mode=$4, last_error='', extract_progress='{"stage":"queued"}', updated_at=NOW()
 WHERE id=$1 AND (status='uploaded' OR (status='extracting' AND extract_progress->>'stage'='preparing'))`, id, attempt, password != "", normalizeArchiveEncodingRequestedModeValue(mode))
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrArchiveBatchBusy
	}
	if s.enqueuer == nil {
		err = errors.New("解压队列不可用")
	} else {
		err = s.enqueuer.EnqueueArchiveExtract(id, password, attempt)
	}
	if err == nil {
		return nil
	}
	// Redis 可能已接收消息，仅允许尚未执行的本次投递变为失败。
	recordCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	tag, recordErr := s.db.Exec(recordCtx, `UPDATE archive_import_batches SET status='failed',last_error=$3,updated_at=NOW()
 WHERE `+currentArchiveAttempt+` AND extract_progress->>'stage'='queued'`, id, attempt, sanitizeArchiveError(err))
	if recordErr != nil {
		return errors.Join(err, recordErr)
	}
	if tag.RowsAffected() == 0 {
		return nil
	}
	return err
}

// 执行锁与工作台互斥锁分开，解压期间进度查询和取消请求不必等待磁盘操作。
func tryArchiveAttemptLock(ctx context.Context, tx pgx.Tx, id uuid.UUID) (bool, error) {
	var locked bool
	err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,49))`, id.String()).Scan(&locked)
	return locked, err
}

const currentArchiveAttempt = `id=$1 AND status='extracting' AND COALESCE(extract_attempt,'00000000-0000-0000-0000-000000000000')=$2`

func (s *ArchiveImportService) ProcessExtractTask(ctx context.Context, id uuid.UUID, password string, attempt uuid.UUID) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if locked, e := tryArchiveAttemptLock(ctx, tx, id); e != nil {
		return e
	} else if !locked {
		// 巡检或取消可能短暂持锁。让队列重试，不能确认消费一条尚未执行的密码消息。
		return ErrArchiveBatchBusy
	}
	var stage string
	err = tx.QueryRow(ctx, `SELECT COALESCE(extract_progress->>'stage','') FROM archive_import_batches WHERE `+currentArchiveAttempt, id, attempt).Scan(&stage)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	batch, err := s.GetBatch(ctx, id)
	if err != nil {
		return err
	}
	mode := batch.EncodingRequestedMode
	if mode == "" {
		mode = archiveEncodingAuto
	}
	if stage == "cancelling" {
		return s.finishArchiveCancellation(ctx, batch, attempt)
	}
	if batch.OriginalPath == "" || batch.ExtractedDir == "" {
		return s.updateArchiveBatchExtractFailure(ctx, id, "failed", "批次路径缺失", mode)
	}
	// 数据库清单和就绪状态原子提交。旧版已登记条目时禁止清空它们的物理文件。
	var populated bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM archive_import_files WHERE batch_id=$1)`, id).Scan(&populated); err != nil {
		return err
	}
	if populated {
		return s.refreshArchiveBatchStats(ctx, id)
	}
	started := time.Now()
	progress := atomic.Pointer[ArchiveExtractProgress]{}
	report := func(b, total, n, count int64) {
		progress.Store(&ArchiveExtractProgress{"extracting", b, total, n, count, started})
	}
	report(0, 0, 0, 0)
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	// 持锁连接定期检查取消；独立写连接只提交可见的进度。
	publish := func() error {
		raw, e := json.Marshal(progress.Load())
		if e != nil {
			return e
		}
		tag, e := s.db.Exec(runCtx, `UPDATE archive_import_batches SET extract_progress=$3,updated_at=NOW() WHERE `+currentArchiveAttempt+` AND COALESCE(extract_progress->>'stage','')<>'cancelling'`, id, attempt, raw)
		if e == nil && tag.RowsAffected() == 0 {
			return context.Canceled
		}
		return e
	}
	if err = publish(); err != nil {
		if ctx.Err() == nil && errors.Is(err, context.Canceled) {
			return s.finishArchiveCancellation(ctx, batch, attempt)
		}
		return err
	}
	stopped := make(chan struct{})
	exited := make(chan error, 1)
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopped:
				exited <- nil
				return
			case <-runCtx.Done():
				exited <- runCtx.Err()
				return
			case <-ticker.C:
				_, e := tx.Exec(runCtx, "SELECT 1")
				if e == nil {
					e = publish()
				}
				if e != nil {
					cancel()
					exited <- e
					return
				}
			}
		}
	}()
	actual, extractErr := s.extractArchive(withArchiveProgress(runCtx, report), batch.ArchiveFormat, batch.OriginalPath, batch.ExtractedDir, strings.TrimSpace(password), mode)
	close(stopped)
	watchErr := <-exited
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if watchErr != nil && !errors.Is(watchErr, context.Canceled) {
		return watchErr
	}
	// 以原子状态切换决定取消和登记的先后顺序，开始登记后不能再取消。
	last := *progress.Load()
	last.Stage = "indexing"
	raw, err := json.Marshal(last)
	if err != nil {
		return err
	}
	tag, err := s.db.Exec(ctx, `UPDATE archive_import_batches SET extract_progress=$3,updated_at=NOW() WHERE `+currentArchiveAttempt+` AND extract_progress->>'stage'<>'cancelling'`, id, attempt, raw)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return s.finishArchiveCancellation(ctx, batch, attempt)
	}
	if extractErr != nil {
		if e := s.updateArchiveBatchExtractFailure(ctx, id, archiveBatchFailureStatus(batch, mode, extractErr), extractErr.Error(), mode); e != nil {
			return e
		}
		return errors.Join(ErrArchiveExtractRecorded, extractErr)
	}
	if err = s.updateArchiveBatchExtractSuccess(ctx, id, mode, actual); err != nil {
		return err
	}
	if err = s.recordArchiveEntries(ctx, id, batch); err != nil {
		if ctx.Err() == nil {
			_, e := s.db.Exec(ctx, `UPDATE archive_import_batches SET status='failed',last_error=$3,updated_at=NOW() WHERE `+currentArchiveAttempt, id, attempt, sanitizeArchiveError(err))
			if e != nil {
				return errors.Join(err, e)
			}
		}
		return err
	}
	return nil
}

func (s *ArchiveImportService) finishArchiveCancellation(ctx context.Context, b models.ArchiveImportBatch, attempt uuid.UUID) error {
	var allowed bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM archive_import_batches WHERE `+currentArchiveAttempt+` AND extract_progress->>'stage'='cancelling' AND NOT EXISTS (SELECT 1 FROM archive_import_files WHERE batch_id=$1))`, b.ID, attempt).Scan(&allowed); err != nil || !allowed {
		return err
	}
	reason := "已取消解压，可重新解压或删除批次"
	if b.ExtractedDir != "" {
		if err := os.RemoveAll(b.ExtractedDir); err != nil {
			reason = "已取消解压，清理未完成，请检查存储后重试或删除批次"
		}
	}
	_, err := s.db.Exec(ctx, `UPDATE archive_import_batches SET status='failed',last_error=$3,extract_progress='{"stage":"cancelled"}',updated_at=NOW() WHERE `+currentArchiveAttempt, b.ID, attempt, reason)
	return err
}

func (s *ArchiveImportService) CancelArchiveExtract(ctx context.Context, id, attempt uuid.UUID) error {
	tag, err := s.db.Exec(ctx, `UPDATE archive_import_batches SET extract_progress=extract_progress||'{"stage":"cancelling"}',updated_at=NOW()
 WHERE `+currentArchiveAttempt+` AND COALESCE(extract_progress->>'stage','') IN ('queued','extracting','cancelling','')
 AND NOT EXISTS (SELECT 1 FROM archive_import_files WHERE batch_id=$1)`, id, attempt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("解压阶段已变化，请刷新批次")
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if locked, e := tryArchiveAttemptLock(ctx, tx, id); e != nil || !locked {
		return e
	}
	b, err := s.GetBatch(ctx, id)
	if err != nil {
		return err
	}
	return s.finishArchiveCancellation(ctx, b, attempt)
}

// Redis 无活动消息且没有持锁执行者时才补投。丢失密码消息后由管理员重新输入。
type archiveAttemptInspector interface {
	ArchiveTaskAlive(uuid.UUID) (bool, error)
}

func (s *ArchiveImportService) reconcileArchiveAttempts(ctx context.Context) error {
	inspector, ok := s.enqueuer.(archiveAttemptInspector)
	if !ok {
		return nil
	}
	rows, err := s.db.Query(ctx, `SELECT id FROM archive_import_batches
 WHERE status IN ('uploaded','extracting') AND updated_at<NOW()-interval '10 minutes'
 ORDER BY updated_at`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	var failures []error
	for _, id := range ids {
		if err := s.recoverArchiveAttempt(ctx, id, inspector); err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}

func (s *ArchiveImportService) recoverArchiveAttempt(ctx context.Context, id uuid.UUID, inspector archiveAttemptInspector) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if locked, e := tryArchiveAttemptLock(ctx, tx, id); e != nil || !locked {
		return e
	}
	var attempt *uuid.UUID
	var secret bool
	var retries int
	var stage, status string
	err = tx.QueryRow(ctx, `SELECT extract_attempt,extract_has_password,extract_recoveries,COALESCE(extract_progress->>'stage',''),status
 FROM archive_import_batches WHERE id=$1 AND status IN ('uploaded','extracting') AND updated_at<NOW()-interval '10 minutes' FOR UPDATE`, id).Scan(&attempt, &secret, &retries, &stage, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if stage == "cancelling" {
		if err = tx.Rollback(ctx); err != nil {
			return err
		}
		return s.CancelArchiveExtract(ctx, id, uuidValue(attempt))
	}
	if attempt != nil && stage != "preparing" {
		alive, e := inspector.ArchiveTaskAlive(*attempt)
		if e != nil || alive {
			return e
		}
	}
	if secret || attempt == nil || retries >= 2 || stage == "preparing" || status == "uploaded" {
		reason := "解压任务中断，请重新解压"
		if secret {
			reason = "解压任务中断，请重新填写密码后解压"
		}
		if _, err = tx.Exec(ctx, `UPDATE archive_import_batches SET status='failed',last_error=$2,updated_at=NOW() WHERE id=$1`, id, reason); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	newID := uuid.New()
	if _, err = tx.Exec(ctx, `UPDATE archive_import_batches SET extract_attempt=$2,extract_recoveries=extract_recoveries+1,
 extract_progress='{"stage":"queued"}',updated_at=NOW() WHERE id=$1`, id, newID); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return s.enqueuer.EnqueueArchiveExtract(id, "", newID)
}

func uuidValue(v *uuid.UUID) uuid.UUID {
	if v == nil {
		return uuid.Nil
	}
	return *v
}
