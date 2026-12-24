package oshash

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
)

const ChunkSize = 64 * 1024

var ErrFileTooSmall = errors.New("file too small for oshash (need >= 128 KiB)")

func Compute(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	return ComputeRanges(info.Size(), func(off int64, b []byte) error {
		_, err := f.ReadAt(b, off)
		return err
	})
}

// ComputeRanges 仅读取原文件首尾各 64 KiB。read 必须填满缓冲区或返回错误。
func ComputeRanges(size int64, read func(int64, []byte) error) (string, error) {
	if size < 2*ChunkSize {
		return "", ErrFileTooSmall
	}
	hash := uint64(size)
	buf := make([]byte, ChunkSize)
	for _, offset := range []int64{0, size - ChunkSize} {
		if err := read(offset, buf); err != nil {
			return "", err
		}
		for i := 0; i < len(buf); i += 8 {
			hash += binary.LittleEndian.Uint64(buf[i : i+8])
		}
	}
	return fmt.Sprintf("%016x", hash), nil
}
