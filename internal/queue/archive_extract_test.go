package queue

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"

	"video-server/internal/services"
)

type extractAttemptRecorder struct{ got uuid.UUID }

func (r *extractAttemptRecorder) ProcessExtractTask(_ context.Context, _ uuid.UUID, _ string, attempt uuid.UUID) error {
	r.got = attempt
	return services.ErrArchiveExtractRecorded
}
func TestArchiveQueueAttempts(t *testing.T) {
	attempt := uuid.New()
	opts := buildArchiveExtractTaskOptions("media", attempt.String())
	assertOption(t, opts, asynq.QueueOpt, "media")
	assertOption(t, opts, asynq.TaskIDOpt, "archive:extract:"+attempt.String())
	assertOption(t, opts, asynq.MaxRetryOpt, 2)
	assertOption(t, opts, asynq.TimeoutOpt, 12*time.Hour)
	recorder := &extractAttemptRecorder{}
	p := &Processor{archiveImport: recorder, logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for _, a := range []uuid.UUID{attempt, uuid.Nil} {
		payload := ArchiveExtractPayload{BatchID: uuid.NewString()}
		if a != uuid.Nil {
			payload.Attempt = a.String()
		}
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		err = p.HandleArchiveExtract(context.Background(), asynq.NewTask(TypeArchiveExtract, raw))
		if recorder.got != a || !errors.Is(err, asynq.SkipRetry) {
			t.Fatalf("尝试编号或终态错误异常: %v %v", recorder.got, err)
		}
	}
}
