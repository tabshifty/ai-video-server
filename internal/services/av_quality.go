package services

import (
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

var (
	errAVNotFound         = errors.New("AV 站点请求失败，状态码=404")
	errAVLoginRequired    = errors.New("需要登录")
	errAVAccessRestricted = errors.New("访问受限")
	errAVAgeRequired      = errors.New("需要年龄验证")
	errAVChallenge        = errors.New("需要人机验证")
	errAVRegion           = errors.New("地区限制")
	errAVEmptyPage        = errors.New("页面为空或未加载")
	avLoginRedirect       = regexp.MustCompile(`(?i)window\.openAuthModal\s*\?\s*window\.openAuthModal\(\s*["']signin["']\s*\)\s*:\s*window\.location\.href\s*=\s*["']/login["']`)
	avPromotion           = regexp.MustCompile(`(?i)(官方\s*(?:app|客户端|客戶端)\s*[:：]|app\.javdb[0-9]*\.|(?:下载|下載|安装|安裝)\s*(?:官方\s*)?app\b|请登录后查看|請登入後查看|^暂无简介$|^暫無簡介$|^暂无剧情简介$)`)
	avPlaceholder         = regexp.MustCompile(`(?i)(?:^|[/_.-])(?:now[-_]?printing|no[-_]?(?:image|photo|cover|picture)|placeholder|spacer|blank)(?:[./_-]|$)`)
)

func avHTTPStatusError(status int) error {
	switch status {
	case http.StatusNotFound:
		return errAVNotFound
	case http.StatusUnauthorized:
		return errAVLoginRequired
	case http.StatusForbidden, http.StatusTooManyRequests, http.StatusUnavailableForLegalReasons:
		return fmt.Errorf("%w（HTTP %d）", errAVAccessRestricted, status)
	}
	return fmt.Errorf("AV 站点请求失败，状态码=%d", status)
}

// 站点会用 200 返回整页登录面板。导航栏和登录弹窗也含同样的密码表单。
func validateAVPage(content string) error { return inspectAVPage(content, nil) }

func inspectAVPage(content string, probe *avSessionProbe) error {
	content = strings.TrimSpace(content)
	if content == "" {
		return errAVEmptyPage
	}
	lower := strings.ToLower(content)
	switch {
	case lower == "captcha", strings.Contains(lower, "cf-chl-") && strings.Contains(lower, "just a moment"), strings.Contains(lower, "ray-id"), strings.Contains(lower, "/cdn-cgi/challenge-platform/") && strings.Contains(lower, "just a moment"):
		return fmt.Errorf("%w（Cloudflare）", errAVChallenge)
	case strings.Contains(lower, "<title>age verification"):
		return errAVAgeRequired
	case strings.Contains(lower, "このページはお住まいの地域からご利用になれません"), strings.Contains(lower, "not available in this region"), strings.Contains(lower, "not available in your region"):
		return errAVRegion
	case strings.Contains(lower, "due to copyright restrictions"):
		return fmt.Errorf("%w（版权限制）", errAVAccessRestricted)
	case strings.Contains(lower, "the owner of this website has banned your access"), strings.Contains(lower, "<title>access denied"):
		return errAVAccessRestricted
	}
	if !strings.Contains(lower, "<") {
		if avLoginRedirect.MatchString(content) {
			return errAVLoginRequired
		}
		return nil
	}
	doc, err := html.Parse(strings.NewReader(content))
	if err != nil {
		return errAVEmptyPage
	}
	if strings.Contains(lower, "openauthmodal") && findFirst(doc, func(n *html.Node) bool {
		return n.Type == html.TextNode && n.Parent.Data == "script" && avLoginRedirect.MatchString(n.Data)
	}) != nil {
		return errAVLoginRequired
	}
	for _, form := range findAll(doc, func(n *html.Node) bool { return n.Data == "form" && n.Type == html.ElementNode }) {
		if !hasClass(form, "auth-view") && !strings.Contains(strings.ToLower(attrValue(form, "action")), "login") {
			continue
		}
		hidden := false
		for p := form.Parent; p != nil; p = p.Parent {
			if (p.Data == "nav" && !hasClass(p, "auth-page")) || p.Data == "dialog" || strings.Contains(attrValue(p, "class"), "modal") || attrValue(p, "role") == "dialog" {
				hidden = true
				break
			}
		}
		if !hidden && findFirst(form, func(n *html.Node) bool {
			return n.Data == "input" && strings.EqualFold(attrValue(n, "type"), "password")
		}) != nil {
			return errAVLoginRequired
		}
	}
	// 仅从官网页面中的退出操作判断登录状态，普通影片信息和导航栏登录入口均不能证明登录成功。
	if probe != nil && findFirst(doc, func(n *html.Node) bool {
		if n.Type != html.ElementNode || (n.Data != "form" && n.Data != "a") {
			return false
		}
		path := attrValue(n, "href")
		if n.Data == "form" {
			path = attrValue(n, "action")
		}
		switch strings.TrimSuffix(path, "/") {
		case "/logout", "/users/sign_out", "/sign_out":
			return true
		}
		return false
	}) != nil {
		probe.loggedIn = true
	}
	// 接受站点的明确“无结果”文案及仅由链接组成的搜索列表。只有空外壳时不报未命中。
	if findFirst(doc, func(n *html.Node) bool {
		if n.Type == html.ElementNode && attrValue(n, "data-page") != "" && (attrValue(n, "type") == "application/json" || strings.HasPrefix(attrValue(n, "data-page"), "{")) {
			return true
		}
		if n.Type == html.TextNode && strings.TrimSpace(n.Data) != "" {
			return n.Parent.Data != "style" && n.Parent.Data != "title" && (n.Parent.Data != "script" || strings.Contains(n.Data, "detailUrl") || attrValue(n.Parent, "type") == "application/ld+json")
		}
		return n.Type == html.ElementNode && (n.Data == "a" && attrValue(n, "href") != "" || n.Data == "img" && attrValue(n, "src") != "")
	}) == nil {
		return errAVEmptyPage
	}
	return nil
}

func avPlaceholderImage(raw string) bool {
	u, err := url.Parse(raw)
	return err != nil || isLikelyLogoURL(u.Path) || avPlaceholder.MatchString(u.Path)
}

func cleanAVField(key, value string) string {
	value = strings.TrimSpace(value)
	switch key {
	case "overview":
		if isLikelyGenericOverview(value) {
			return ""
		}
	case "poster_url", "thumb_url", "poster_thumb_url", "samples", "stills", "screenshots", "sample_images", "fanart", "extrafanart":
		var kept []string
		for _, s := range strings.Split(value, "、") {
			if s = strings.TrimSpace(s); isAbsoluteHTTPURL(s) && !avPlaceholderImage(s) {
				kept = append(kept, s)
			}
		}
		return strings.Join(kept, "、")
	}
	return value
}

func sanitizeAVCandidate(c *avScrapeCandidate) {
	c.Overview = cleanAVField("overview", c.Overview)
	c.PosterURL = cleanAVField("poster_url", c.PosterURL)
	c.ThumbURL = cleanAVField("thumb_url", c.ThumbURL)
	c.Raw = maps.Clone(c.Raw)
	for _, key := range []string{"overview", "poster_url", "thumb_url", "poster_thumb_url", "samples", "stills", "screenshots", "sample_images", "fanart", "extrafanart"} {
		if raw, ok := c.Raw[key]; ok {
			value := avValues(raw)
			if cleaned := cleanAVField(key, value); cleaned != value {
				if _, scalar := raw.(string); scalar {
					c.Raw[key] = cleaned
				} else if cleaned == "" {
					delete(c.Raw, key)
				} else {
					c.Raw[key] = strings.Split(cleaned, "、")
				}
			}
		}
	}
}
