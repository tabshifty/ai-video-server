package services

import (
	"context"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"

	"video-server/internal/models"
)

// 封套通常为「背面、书脊、正面」。正面宽度由书脊右界决定，强制 2:3 会切掉左侧标题。
func avPortraitRect(src image.Image) image.Rectangle {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w*3 <= h*2 {
		top := b.Min.Y + (h-w*3/2)/2
		return image.Rect(b.Min.X, top, b.Max.X, top+w*3/2)
	}
	left := b.Max.X - h*2/3
	if w*100 >= h*135 && w*100 <= h*195 {
		if edge := avSpineEdge(src); edge != 0 {
			left = edge
		} else if w*100 >= h*145 && w*100 <= h*155 {
			// 常规封套的书脊约占 5%，低对比度时向左取整，保留完整正面。
			left = b.Min.X + w*525/1000
		}
	}
	return image.Rect(left, b.Min.Y, b.Max.X, b.Max.Y)
}

// 在中线右侧寻找贯穿大部分高度的垂直色差。限制采样行数和单行贡献，避免局部文字干扰。
func avSpineEdge(src image.Image) int {
	b := src.Bounds()
	rows := min(192, b.Dy())
	best, score := 0, 0
	for x := b.Min.X + b.Dx()*51/100; x <= b.Min.X+b.Dx()*55/100; x++ {
		strong, total := 0, 0
		for i := 0; i < rows; i++ {
			y := b.Min.Y + (2*i+1)*b.Dy()/(2*rows)
			r, g, blue, _ := src.At(x, y).RGBA()
			pr, pg, pb, _ := src.At(x-1, y).RGBA()
			diff := (absChannel(r, pr) + absChannel(g, pg) + absChannel(blue, pb)) / (3 * 257)
			if diff >= 10 {
				strong++
			}
			total += min(diff, 70)
		}
		if strong*100 >= rows*55 && total >= rows*18 && total > score {
			best, score = x, total
		}
	}
	return best
}

func absChannel(a, b uint32) int {
	return max(int(a), int(b)) - min(int(a), int(b))
}

// AVPortraitPath 为已鉴权的横图按需缓存正面。原图 ID 对应不可变文件，派生图按算法版本隔离。
func (s *ScraperService) AVPortraitPath(ctx context.Context, id uuid.UUID) (string, error) {
	original := s.AVImagePath(id)
	path := strings.TrimSuffix(original, ".jpg") + "-" + models.AVPortraitVariant + ".jpg"
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	select {
	case s.avPortraitSlots <- struct{}{}:
		defer func() { <-s.avPortraitSlots }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if _, err := os.Stat(path); err == nil {
		return path, nil
	}
	file, err := os.Open(original)
	if err != nil {
		return "", err
	}
	defer file.Close()
	src, _, err := readAVImage(file)
	if err != nil {
		return "", err
	}
	portrait, err := avPortraitImage(src)
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".portrait-*.jpg")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	err = jpeg.Encode(tmp, portrait, &jpeg.Options{Quality: 90})
	closeErr := tmp.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if err = os.Rename(tmp.Name(), path); err != nil {
		return "", err
	}
	return path, nil
}
