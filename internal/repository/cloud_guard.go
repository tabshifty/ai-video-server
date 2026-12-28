package repository

import "video-server/internal/cloudguard"

// CloudGuard shares the database, not a process-local quota.
func (r *VideoRepository) CloudGuard() *cloudguard.Guard { return cloudguard.New(r.pool) }
