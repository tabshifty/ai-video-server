package handlers

import (
	"testing"

	"video-server/internal/models"
)

func TestShouldEnqueueAdminScrapeConfirmTranscodeSkipsAV(t *testing.T) {
	t.Parallel()

	video := models.Video{
		Type:         "av",
		Status:       "uploaded",
		OriginalPath: "/tmp/demo.mkv",
	}
	if shouldEnqueueAdminScrapeConfirmTranscode(video) {
		t.Fatalf("expected av manual confirm to skip transcode enqueue")
	}
}

func TestMovieConfirmNeverTranscodes(t *testing.T) {
	for _, state := range []string{"ready", "uploaded", "processing", "scraping"} {
		if shouldEnqueueAdminScrapeConfirmTranscode(models.Video{Type: "movie", Status: state, OriginalPath: "source.mp4"}) {
			t.Fatal(state)
		}
	}
}
