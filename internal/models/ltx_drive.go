package models

import (
	"github.com/google/uuid"
	"video-server/internal/cloud"
)

// LTXDriveFile 只向管理员返回候选身份和判断依据，网盘凭据保留在服务端。
type LTXDriveFile struct {
	ID       uuid.UUID       `json:"id"`
	Path     string          `json:"path"`
	Size     int64           `json:"size"`
	Duration int             `json:"duration"`
	Code     string          `json:"code"`
	Reason   string          `json:"reason"`
	Suspect  bool            `json:"suspect"`
	File     cloud.DriveFile `json:"-"`
}
