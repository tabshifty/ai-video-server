package services

import (
	"context"
	"time"
)

// orderedAVReads 将独立请求分给两个工作协程，每个结果只消费一次。按配置顺序
// 消费而不是按响应顺序合并，避免慢站点改变发行冲突判定和同分候选顺序。
func orderedAVReads[T any](ctx context.Context, n int, parallel bool, read func(int) T) func(int) T {
	if !parallel || n < 2 {
		return read
	}
	jobs := make(chan int, n)
	results := make([]chan T, n)
	for i := range n {
		results[i] = make(chan T, 1)
		jobs <- i
	}
	close(jobs)
	for range 2 {
		go func() {
			for i := range jobs {
				if ctx.Err() == nil {
					results[i] <- read(i)
				}
				close(results[i])
			}
		}()
	}
	return func(i int) T { return <-results[i] }
}

// 单站预算覆盖搜索、详情及补充资料。每一跳仍沿用 AV 网络配置的超时与限速。
func (s *ScraperService) fc2SiteBudget(cfg AVScraperSiteConfig, site string) time.Duration {
	p := cfg.Network.Sites[site]
	timeout := s.avTimeout
	if p.Timeout > 0 {
		timeout = time.Duration(p.Timeout) * time.Second
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	budget := timeout * time.Duration(3+p.Retries)
	if budget > 90*time.Second {
		return 90 * time.Second
	}
	return budget
}

type avSourceSearch struct {
	run  *avScrapeRunContext
	hits []avScrapeCandidate
	err  error
}

func (r *avScrapeRunContext) appendSite(t avScrapeTrace) {
	r.setSource(t.Source)
	for _, q := range t.SearchQueries {
		r.addSearchQuery(q)
	}
	for _, u := range t.SearchURLs {
		r.addSearchURL(u)
	}
	for _, u := range t.DetailURLs {
		r.addDetailURL(u)
	}
	r.trace.Steps = append(r.trace.Steps, t.Steps...)
	r.trace.Errors = append(r.trace.Errors, t.Errors...)
}
