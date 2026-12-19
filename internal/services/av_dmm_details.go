package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

// DMM 的三套接口字段含义不同。先按接口校验内容标识，再整理为同一个站点候选。
type dmmDetails struct {
	title, plot, poster, cover, trailer        string
	release, distribution, number              string
	studio, publisher, series, runtime, rating string
	actors, directors, tags, samples           []string
}

func (c *dmmAVCrawler) FetchByDetailURL(ctx context.Context, run *avScrapeRunContext, address string) (avScrapeCandidate, error) {
	address = strings.TrimSpace(address)
	u, err := url.Parse(address)
	base, _ := url.Parse(c.svc.avSiteBaseURL("dmm", "https://www.dmm.co.jp"))
	id, category := extractDMMContentID(address), dmmParseCategory(address)
	if err != nil || !dmmAllowedURL(u, base) || id == "" || category == dmmCategoryOther {
		return avScrapeCandidate{}, fmt.Errorf("%w：不支持的 DMM 详情地址", errAVParse)
	}
	if run != nil {
		run.addDetailURL(address)
	}
	var page dmmDetails
	switch {
	case category == dmmCategoryFanzaTV || category == dmmCategoryDMMTV || u.Hostname() == "video.dmm.co.jp":
		page, err = c.dmmGraphQL(ctx, id, category)
	default:
		var root *html.Node
		var body string
		root, body, err = c.fetchDMMHTMLDocument(ctx, address, map[string]string{"Cookie": "age_check_done=1"})
		if err == nil && dmmIsRegionBlocked(body) {
			err = errAVAccessRestricted
		}
		if err == nil {
			page, err = dmmHTMLDetails(root, address, category)
		}
	}
	if err != nil {
		return avScrapeCandidate{}, err
	}
	if strings.TrimSpace(page.title) == "" {
		return avScrapeCandidate{}, fmt.Errorf("%w：DMM 详情缺少标题", errAVParse)
	}
	// DMM TV 的季 ID 不能代替影片番号，只供手动详情预览。
	if category != dmmCategoryDMMTV {
		code := dmmDetailCode(id, category, page.number)
		if code == "" {
			return avScrapeCandidate{}, fmt.Errorf("%w：DMM 内容标识与详情番号不一致", errAVParse)
		}
		page.number = code
	}
	if isLikelyGenericOverview(page.plot) {
		page.plot = ""
	}
	if dt, e := time.Parse(time.RFC3339, page.distribution); e == nil {
		if _, offset := dt.Zone(); offset == 0 {
			page.distribution = dt.In(time.FixedZone("JST", 9*3600)).Format("2006-01-02")
		}
	}
	page.release = normalizeAVDate(page.release)
	return avScrapeCandidate{
		Source: "dmm", ExternalID: address, DetailURL: address, Code: page.number,
		Title: page.title, Actors: page.actors, Overview: page.plot, ReleaseDate: page.release,
		PosterURL: page.poster, ThumbURL: page.cover,
		Raw: map[string]any{
			"site": "dmm", "detail_url": address, "external_id": address,
			"content_id": id, "category": category, "search_category": category, "av_code": page.number,
			"title": page.title, "actors": page.actors, "overview": page.plot, "original_plot": page.plot,
			"poster_url": page.poster, "thumb_url": page.cover, "extrafanart": dedupeStrings(page.samples),
			"release_date": page.release, "distribution_date": normalizeAVDate(page.distribution),
			"studio": page.studio, "publisher": page.publisher, "series": page.series, "directors": page.directors,
			"tags": page.tags, "runtime": page.runtime, "rating": page.rating, "trailer_url": page.trailer,
		},
	}, nil
}

func dmmDetailCode(id, category, declared string) string {
	parts := dmmItemParts(id, category)
	if parts == nil {
		return ""
	}
	serial := parts[2]
	if category == dmmCategoryDigital || category == dmmCategoryFanzaTV {
		serial = dmmSerial(serial)
	}
	code := strings.ToUpper(parts[1]) + "-" + serial
	if declared != "" {
		if strings.EqualFold(declared, id) || avNumberMatch(declared, code) == avMatchExact {
			return code
		}
		return ""
	}
	// 未声明品番时，不能把其他发行的额外字母后缀静默去掉。
	switch parts[3] {
	case "", "r", "a", "v", "so", "sp", "tk", "tk1", "hd", "hhb", "hib":
		return code
	default:
		return ""
	}
}

func dmmRating(value float64) string {
	if value <= 0 || value > 5 {
		return ""
	}
	return strconv.FormatFloat(value, 'f', -1, 64) + "/5"
}

func dmmMinutes(seconds int) string {
	if seconds < 60 {
		return ""
	}
	return strconv.Itoa(seconds / 60)
}

var dmmSampleFile = regexp.MustCompile(`([0-9])(-[0-9]+\.jpg)$`)

func dmmSampleImage(address string) string {
	return dmmSampleFile.ReplaceAllString(address, "${1}jp$2")
}

// 同一代际的数字版与 FANZA TV 共享人员和分类字段，但图片、评分、时长分别读取。
type dmmPeople struct {
	ID, Title, Description       string
	Maker, Label, Series         dmmFanzaTVItem
	Actresses, Directors, Genres []dmmFanzaTVItem
}

func (p dmmPeople) details() dmmDetails {
	return dmmDetails{title: p.Title, plot: stripHTMLText(p.Description), studio: p.Maker.Name, publisher: p.Label.Name, series: p.Series.Name,
		actors: dmmItemNames(p.Actresses), directors: dmmItemNames(p.Directors), tags: dmmItemNames(p.Genres)}
}

type dmmGraphResult struct {
	Errors []struct{ Message string }
	Data   struct {
		PpvContent struct {
			dmmPeople
			DeliveryStartDate string
			Duration          int
			PackageImage      struct{ LargeUrl, MediumUrl string }
			SampleImages      []struct{ ImageURL, LargeImageURL string }
			Sample2DMovie     struct{ HighestMovieURL string }
		}
		ReviewSummary struct{ Average float64 }
		FanzaTVPlus   struct {
			Content struct {
				dmmPeople
				StartDeliveryAt, PackageImage, PackageLargeImage string
				PlayInfo                                         struct{ Duration int }
				ReviewSummary                                    struct{ AveragePoint float64 }
				SamplePictures                                   []struct{ ImageLarge string }
				SampleMovie                                      struct{ URL string }
			}
		}
		Video struct {
			ID, TitleName, Description, StartPublicAt, KeyVisualImage, PackageImage string
			Genres                                                                  []dmmFanzaTVItem
			Casts                                                                   []struct{ ActorName string }
			Staffs                                                                  []struct{ RoleName, StaffName string }
			ReviewSummary                                                           struct{ AveragePoint float64 }
		}
	}
}

const dmmSharedFields = `id title actresses{name} maker{name} directors{name} label{name} genres{name} series{name}`

func (c *dmmAVCrawler) dmmGraphQL(ctx context.Context, id, category string) (dmmDetails, error) {
	var endpoint, query string
	switch category {
	case dmmCategoryDigital:
		endpoint = "https://api.video.dmm.co.jp/graphql"
		query = `query Detail($id: ID!) { ppvContent(id: $id) {` + dmmSharedFields + ` description duration deliveryStartDate packageImage{mediumUrl largeUrl}
		sample2DMovie{highestMovieUrl} sampleImages{largeImageUrl imageUrl}} reviewSummary(contentId: $id){average} }`
	case dmmCategoryFanzaTV:
		endpoint = "https://api.tv.dmm.co.jp/graphql"
		query = `query Detail($id: ID!) { fanzaTvPlus(device: BROWSER) { content(id: $id, isForeign: false) {` + dmmSharedFields + `
		description(format: HTML) startDeliveryAt playInfo{duration} sampleMovie{url} samplePictures{imageLarge}
		packageImage packageLargeImage reviewSummary{averagePoint} } } }`
	case dmmCategoryDMMTV:
		endpoint = "https://api.tv.dmm.com/graphql"
		query = `query Detail($id: ID!) {video(id: $id) {id titleName description(format: HTML) startPublicAt keyVisualImage packageImage
		staffs{roleName staffName} casts{actorName} genres{name} ... on VideoSeason {reviewSummary{averagePoint}} ... on VideoLegacySeason {reviewSummary{averagePoint}}} }`
	}
	var result dmmGraphResult
	payload := map[string]any{"operationName": "Detail", "variables": map[string]string{"id": id}, "query": query}
	if err := c.postDMMJSON(ctx, endpoint, payload, map[string]string{"Accept": "application/json"}, &result); err != nil {
		return dmmDetails{}, err
	}
	for _, e := range result.Errors {
		if dmmIsRegionBlocked(e.Message) {
			return dmmDetails{}, errAVAccessRestricted
		}
	}
	data := result.Data
	var page dmmDetails
	var actual string
	switch category {
	case dmmCategoryDigital:
		p := data.PpvContent
		actual = p.ID
		page = p.details()
		page.distribution = p.DeliveryStartDate
		page.rating = dmmRating(data.ReviewSummary.Average)
		page.runtime = dmmMinutes(p.Duration)
		page.poster = p.PackageImage.MediumUrl
		page.cover = firstNonEmptyString(p.PackageImage.LargeUrl, page.poster)
		page.trailer = p.Sample2DMovie.HighestMovieURL
		for _, image := range p.SampleImages {
			page.samples = appendUniqueString(page.samples, firstNonEmptyString(image.LargeImageURL, dmmSampleImage(image.ImageURL)))
		}
	case dmmCategoryFanzaTV:
		p := data.FanzaTVPlus.Content
		actual = p.ID
		page = p.details()
		page.distribution = p.StartDeliveryAt
		page.runtime = dmmMinutes(p.PlayInfo.Duration)
		page.rating = dmmRating(p.ReviewSummary.AveragePoint)
		page.poster, page.cover = p.PackageImage, p.PackageLargeImage
		page.trailer = firstNonEmptyString(dmmFanzaTrailer(p.SampleMovie.URL), p.SampleMovie.URL)
		for _, image := range p.SamplePictures {
			page.samples = appendUniqueString(page.samples, image.ImageLarge)
		}
	case dmmCategoryDMMTV:
		p := data.Video
		actual = p.ID
		page.title, page.plot, page.distribution = p.TitleName, stripHTMLText(p.Description), p.StartPublicAt
		page.rating = dmmRating(p.ReviewSummary.AveragePoint)
		page.poster, page.cover = p.KeyVisualImage, p.PackageImage
		page.tags = dmmItemNames(p.Genres)
		for _, actor := range p.Casts {
			page.actors = appendUniqueString(page.actors, actor.ActorName)
		}
		for _, staff := range p.Staffs {
			switch staff.RoleName {
			case "監督":
				page.directors = appendUniqueString(page.directors, staff.StaffName)
			case "制作", "制作著作", "制作プロダクション":
				page.studio = firstNonEmptyString(page.studio, staff.StaffName)
			}
		}
	}
	if !strings.EqualFold(actual, id) {
		return dmmDetails{}, fmt.Errorf("%w：DMM 接口缺少有效的内容标识", errAVParse)
	}
	return page, nil
}

// 商品页的新旧布局分别以 dt/dd、表格相邻单元格表达字段，禁止跨字段取值。
func dmmLabels(root *html.Node) map[string][]string {
	fields := map[string][]string{}
	for _, node := range findAll(root, func(n *html.Node) bool {
		return n.Type == html.ElementNode && (n.Data == "dt" || n.Data == "th" || n.Data == "td")
	}) {
		next := node.NextSibling
		for next != nil && next.Type != html.ElementNode {
			next = next.NextSibling
		}
		if next == nil || (node.Data == "dt" && next.Data != "dd") || (node.Data != "dt" && next.Data != "td") {
			continue
		}
		k := strings.TrimRight(nodeText(node), "：: ")
		if len(fields[k]) != 0 {
			continue
		}
		for _, link := range findAll(next, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "a" }) {
			fields[k] = appendUniqueString(fields[k], nodeText(link))
		}
		if len(fields[k]) == 0 {
			fields[k] = appendUniqueString(nil, nodeText(next))
		}
	}
	return fields
}

var dmmRuntimeText = regexp.MustCompile(`[0-9]+`)

func dmmHTMLDetails(root *html.Node, address, category string) (dmmDetails, error) {
	fields := dmmLabels(root)
	one := func(keys ...string) string {
		for _, k := range keys {
			if v := fields[k]; len(v) > 0 {
				return v[0]
			}
		}
		return ""
	}
	var page dmmDetails
	page.title = nodeText(findFirst(root, func(n *html.Node) bool { return n.Type == html.ElementNode && n.Data == "h1" }))
	page.number = one("Number", "品番", "商品番号", "貸出品番")
	page.studio = one("メーカー", "制作")
	page.publisher = one("レーベル")
	page.series = one("シリーズ")
	page.actors, page.directors, page.tags = fields["出演者"], fields["監督"], fields["ジャンル"]
	page.runtime = dmmRuntimeText.FindString(one("収録時間", "再生時間"))
	page.release = one("Release Date", "発売日")
	page.distribution = one("配信開始日")
	if category == dmmCategoryRental {
		page.distribution = one("貸出開始日", "レンタル開始日")
	}
	if len(page.actors) == 0 {
		panel := findFirst(root, func(n *html.Node) bool { return attrValue(n, "id") == "performer" })
		for _, a := range findAll(panel, func(n *html.Node) bool { return n.Data == "a" }) {
			page.actors = appendUniqueString(page.actors, nodeText(a))
		}
	}
	meta := findFirstAttr(root, func(n *html.Node) bool { return n.Data == "meta" && attrValue(n, "property") == "og:image" }, "content")
	page.poster = toAbsoluteURL(address, strings.Replace(meta, "pl.jpg", "ps.jpg", 1))
	page.cover = toAbsoluteURL(address, strings.Replace(meta, "ps.jpg", "pl.jpg", 1))
	desc := findFirst(root, func(n *html.Node) bool {
		return n.Data == "p" && (hasClass(n, "mg-b20") || category == dmmCategoryRental && hasClass(n.Parent, "clear"))
	})
	page.plot = nodeText(desc)
	for _, block := range findAll(root, func(n *html.Node) bool {
		return attrValue(n, "id") == "sample-image-block" || attrValue(n, "name") == "sample-image"
	}) {
		for _, img := range findAll(block, func(n *html.Node) bool { return n.Data == "img" || n.Data == "a" }) {
			v := firstNonEmptyString(attrValue(img, "data-lazy"), attrValue(img, "src"), attrValue(img, "href"))
			if strings.Contains(v, ".jpg") {
				page.samples = appendUniqueString(page.samples, dmmSampleImage(toAbsoluteURL(address, v)))
			}
		}
	}
	for _, script := range findAll(root, func(n *html.Node) bool { return n.Data == "script" && attrValue(n, "type") == "application/ld+json" }) {
		raw := rawNodeText(script)
		var product struct {
			Name, Description, SKU string
			Image                  any
			Brand                  dmmFanzaTVItem
			AggregateRating        struct{ RatingValue any }
			SubjectOf              struct {
				ContentURL, UploadDate string
				Genre                  []string
			}
		}
		if json.Unmarshal([]byte(raw), &product) != nil || product.Name == "" {
			continue
		}
		if product.SKU != "" && !strings.EqualFold(product.SKU, extractDMMContentID(address)) && dmmDetailCode(extractDMMContentID(address), category, product.SKU) == "" {
			return dmmDetails{}, errAVParse
		}
		if image := avValues(product.Image); image != "" {
			first, _, _ := strings.Cut(image, "、")
			page.poster = toAbsoluteURL(address, strings.Replace(first, "pl.jpg", "ps.jpg", 1))
			page.cover = toAbsoluteURL(address, strings.Replace(first, "ps.jpg", "pl.jpg", 1))
		}
		page.title = firstNonEmptyString(page.title, product.Name)
		page.plot = firstNonEmptyString(page.plot, stripHTMLText(product.Description))
		page.studio = firstNonEmptyString(page.studio, product.Brand.Name)
		page.distribution = firstNonEmptyString(page.distribution, product.SubjectOf.UploadDate)
		page.trailer = product.SubjectOf.ContentURL
		if len(page.actors) == 0 {
			page.actors = extractJSONLDActorNames(raw)
		}
		if len(page.tags) == 0 {
			page.tags = product.SubjectOf.Genre
		}
		rating, _ := strconv.ParseFloat(fmt.Sprint(product.AggregateRating.RatingValue), 64)
		page.rating = dmmRating(rating)
		break
	}
	if page.number == "" && page.studio == "" && page.release == "" && page.distribution == "" && page.runtime == "" && len(page.actors) == 0 {
		return dmmDetails{}, errAVParse
	}
	return page, nil
}
