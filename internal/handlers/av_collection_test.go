package handlers

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/google/uuid"
	"video-server/internal/models"
)

func TestAVCollectionCoverValidation(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	id := uuid.New()
	for _, tc := range []struct {
		name           string
		in             models.AVCollectionInput
		creating, want bool
	}{
		{"保留", models.AVCollectionInput{}, false, true},
		{"上传", models.AVCollectionInput{CoverAction: "upload", CoverData: buf.Bytes()}, true, true},
		{"截断", models.AVCollectionInput{CoverAction: "upload", CoverData: buf.Bytes()[:40]}, true, false},
		{"超限", models.AVCollectionInput{CoverAction: "upload", CoverData: make([]byte, 2<<20+1)}, false, false},
		{"新建没有成员", models.AVCollectionInput{CoverAction: "video", CoverVideoID: &id}, true, false},
		{"成员", models.AVCollectionInput{CoverAction: "video", CoverVideoID: &id}, false, true},
		{"冲突", models.AVCollectionInput{CoverAction: "video", CoverVideoID: &id, CoverData: buf.Bytes()}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if validAVCover(tc.in, tc.creating) != tc.want {
				t.Fatal("封面校验不符合预期")
			}
		})
	}
}
