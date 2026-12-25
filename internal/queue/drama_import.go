package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

// TypeDramaImport imports one downloaded archive/directory into a drama.
const TypeDramaImport = "drama:import"

type DramaImportPayload struct {
	BatchID  string `json:"batch_id"`
	Password string `json:"password,omitempty"`
}

func buildDramaImportTaskOptions(batchID uuid.UUID, archiveQueue string) []asynq.Option {
	return []asynq.Option{
		asynq.MaxRetry(0),
		asynq.ProcessIn(1 * time.Second),
		asynq.Queue(archiveQueue),
		asynq.Timeout(12 * time.Hour),
		// 同一批次重复投递保留一条任务，重试不会并发导入。
		asynq.TaskID("drama:import:" + batchID.String()),
	}
}

func (e *Enqueuer) EnqueueDramaImport(batchID uuid.UUID, password string) error {
	payload, err := json.Marshal(DramaImportPayload{BatchID: batchID.String(), Password: password})
	if err != nil {
		return fmt.Errorf("marshal drama import payload: %w", err)
	}
	if _, err := e.client.Enqueue(asynq.NewTask(TypeDramaImport, payload), buildDramaImportTaskOptions(batchID, e.archiveQueue)...); err != nil {
		return fmt.Errorf("enqueue drama import task: %w", err)
	}
	return nil
}

type DramaImportProcessor interface {
	Process(ctx context.Context, batchID uuid.UUID, password string) error
}

func (p *Processor) SetDramaImportService(svc DramaImportProcessor) {
	p.dramaImport = svc
}

func (p *Processor) HandleDramaImport(ctx context.Context, task *asynq.Task) error {
	if p.dramaImport == nil {
		return fmt.Errorf("drama import service unavailable")
	}
	var payload DramaImportPayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return fmt.Errorf("unmarshal drama import payload: %w", err)
	}
	batchID, err := uuid.Parse(payload.BatchID)
	if err != nil {
		return fmt.Errorf("invalid drama import batch id: %w", err)
	}
	if err := p.dramaImport.Process(ctx, batchID, payload.Password); err != nil {
		p.logger.Error("drama import task failed", "batch_id", batchID.String(), "error", err)
		return err
	}
	return nil
}
