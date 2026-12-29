package ffmpeg

import "strings"

// 持续排空管道，保留起始诊断和末尾原因，避免损坏片源产生无界日志。
type diagnosticBuffer struct {
	head, tail []byte
}

func (b *diagnosticBuffer) Write(p []byte) (int, error) {
	const limit = 8192
	n := len(p)
	take := min(limit-len(b.head), n)
	b.head = append(b.head, p[:take]...)
	p = p[take:]
	if len(p) >= limit {
		b.tail = append(b.tail[:0], p[len(p)-limit:]...)
	} else if overflow := len(b.tail) + len(p) - limit; overflow > 0 {
		b.tail = b.tail[:copy(b.tail, b.tail[overflow:])]
	}
	if len(p) < limit {
		b.tail = append(b.tail, p...)
	}
	return n, nil
}

func (b *diagnosticBuffer) String() string { return string(b.head) + string(b.tail) }

// 同时出现读取异常与不完整数据时优先保留前者，不能据此判定源损坏。
func storageDiagnostic(stderr string) string {
	return firstDiagnostic(stderr, "No space left on device", "Disk quota exceeded", "Permission denied",
		"Read-only file system", "No such file or directory", "Input/output error", "Operation timed out", "Connection timed out")
}

func firstDiagnostic(stderr string, messages ...string) string {
	lower := strings.ToLower(stderr)
	for _, msg := range messages {
		if strings.Contains(lower, strings.ToLower(msg)) {
			return msg
		}
	}
	return ""
}

// 只向任务和队列回传固定摘要，不保存可能含有本地路径的完整命令输出。
func transcodeDiagnostic(stderr string) string {
	if msg := storageDiagnostic(stderr); msg != "" {
		return msg
	}
	if msg := firstDiagnostic(stderr, "Cannot create compression session", "No such filter", "Invalid NAL unit size",
		"Invalid data found when processing input", "Error while opening encoder", "Error submitting packet to decoder",
		"Error opening output file", "Error opening input"); msg != "" {
		return msg
	}
	return "编码或封装失败，请检查输入格式与编码器"
}
