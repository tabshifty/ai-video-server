package cloudguard

import (
	"context"
	"io"
	"time"

	"golang.org/x/time/rate"
)

// Reader charges actual bytes, refreshing the ticket and yielding to playback
// between reads. Close releases unused bytes even on cancellation.
type Reader struct {
	ctx   context.Context
	body  io.ReadCloser
	lease *Lease
	limit *rate.Limiter
	check time.Time
	used  int64
}

func (l *Lease) Reader(ctx context.Context, body io.ReadCloser) *Reader {
	r := &Reader{ctx: ctx, body: body, lease: l, check: time.Now().Add(time.Second)}
	if l.BytesPerSecond > 0 {
		r.limit = rate.NewLimiter(rate.Limit(l.BytesPerSecond), 32<<10)
	}
	return r
}
func (r *Reader) Read(p []byte) (int, error) {
	if time.Now().After(r.check) {
		if !r.lease.Active(r.ctx) {
			return 0, ErrWait
		}
		r.check = time.Now().Add(time.Second)
	}
	if r.limit != nil {
		p = p[:min(len(p), r.limit.Burst())]
	}
	n, err := r.body.Read(p)
	r.used += int64(n)
	if n > 0 && r.limit != nil {
		if e := r.limit.WaitN(r.ctx, n); e != nil {
			return n, e
		}
	}
	return n, err
}
func (r *Reader) Close() error {
	err := r.body.Close()
	if e := r.lease.End(r.used); e != nil {
		return e
	}
	return err
}
