package services

import (
	"testing"

	"video-server/internal/models"
)

func TestTVReleaseHelpers(t *testing.T) {
	t.Parallel()

	items := []models.AdminTvAppReleaseABIItem{
		{ABI: models.TVABIArm64},
	}
	if got := TVReleaseUploadedABIs(items); len(got) != 1 || got[0] != models.TVABIArm64 {
		t.Fatalf("TVReleaseUploadedABIs() = %#v", got)
	}
	if got := TVReleaseMissingABIs(items); len(got) != 1 || got[0] != models.TVABIArmV7 {
		t.Fatalf("TVReleaseMissingABIs() = %#v", got)
	}
	if TVReleaseABIComplete(items) {
		t.Fatal("expected ABI set to be incomplete")
	}
	if got := NormalizeTVReleaseStatus(true, items); got != models.TVReleaseStatusPublishedMissing {
		t.Fatalf("NormalizeTVReleaseStatus() = %q, want %q", got, models.TVReleaseStatusPublishedMissing)
	}
}
