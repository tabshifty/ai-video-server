package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"video-server/internal/services"
)

type ArchiveExtractPayload struct {
	Attempt  string `json:"attempt,omitempty"`
	BatchID  string `json:"batch_id"`
	Password string `json:"password,omitempty"`
}

func buildArchiveExtractTaskOptions(queueName, attempt string) []asynq.Option {
	return []asynq.Option{
		asynq.TaskID(TypeArchiveExtract + ":" + attempt),
		asynq.MaxRetry(2),
		asynq.ProcessIn(1 * time.Second),
		asynq.Queue(queueName),
		asynq.Timeout(12 * time.Hour),
	}
}

func (e *Enqueuer) EnqueueArchiveExtract(payloadIn ArchiveExtractPayload) error {
	payload, err := json.Marshal(payloadIn)
	if err != nil {
		return fmt.Errorf("marshal archive extract payload: %w", err)
	}
	_, err = e.client.Enqueue(
		asynq.NewTask(TypeArchiveExtract, payload),
		buildArchiveExtractTaskOptions(e.archiveQueue, payloadIn.Attempt)...,
	)
	if errors.Is(err, asynq.ErrTaskIDConflict) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("enqueue archive extract task: %w", err)
	}
	return nil
}

const archiveExtractQueue = "archive"

func (p *Processor) HandleArchiveExtract(ctx context.Context, task *asynq.Task) error {
	if p.archiveImport == nil {
		return fmt.Errorf("archive extract service unavailable")
	}
	var payload ArchiveExtractPayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return fmt.Errorf("unmarshal archive extract payload: %w", err)
	}
	batchID, err := uuid.Parse(payload.BatchID)
	if err != nil {
		return fmt.Errorf("invalid archive batch id: %w", err)
	}
	var attempt uuid.UUID
	if payload.Attempt != "" {
		attempt, err = uuid.Parse(payload.Attempt)
		if err != nil {
			return fmt.Errorf("invalid archive attempt: %w", err)
		}
	}
	if err := p.archiveImport.ProcessExtractTask(ctx, batchID, payload.Password, attempt); err != nil {
		p.logger.Error("archive extract task failed", "batch_id", batchID.String(), "error", err)
		if errors.Is(err, services.ErrArchiveExtractRecorded) {
			return fmt.Errorf("%w: %w", asynq.SkipRetry, err)
		}
		return err
	}
	p.logger.Info("archive extract task completed", "batch_id", batchID.String())
	return nil
}

// SetArchiveQueue 在启动消费者前配置解压、短剧导入及工作台共用的归档队列。
func (e *Enqueuer) SetArchiveQueue(name string) {
	if name != "" {
		e.archiveQueue = name
	}
}

// ArchiveTaskAlive 只对超时批次检查，避免误判仍在队列中等待的大包。
func (e *Enqueuer) ArchiveTaskAlive(attempt uuid.UUID) (bool, error) {
	inspector := asynq.NewInspector(e.redisOpt)
	defer inspector.Close()
	task, err := inspector.GetTaskInfo(e.archiveQueue, TypeArchiveExtract+":"+attempt.String())
	if errors.Is(err, asynq.ErrTaskNotFound) || errors.Is(err, asynq.ErrQueueNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return task.State != asynq.TaskStateArchived && task.State != asynq.TaskStateCompleted, nil
}
