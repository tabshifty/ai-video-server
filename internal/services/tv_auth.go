package services

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"video-server/internal/models"
	"video-server/internal/repository"
)

const (
	tvAuthSessionTTL         = 5 * time.Minute
	tvAuthPollIntervalSecond = 5
)

type tvAuthRepository interface {
	CreateTVAuthSession(ctx context.Context, session models.TvAuthSession) error
	GetTVAuthSession(ctx context.Context, sessionID uuid.UUID) (models.TvAuthSession, error)
	UpdateTVAuthSessionExpired(ctx context.Context, sessionID uuid.UUID) error
	ApproveTVAuthSession(ctx context.Context, sessionID uuid.UUID, user models.User, tokens models.AuthTokens, approvedAt time.Time) error
	DenyTVAuthSession(ctx context.Context, sessionID uuid.UUID) error
	GetUserByID(ctx context.Context, userID uuid.UUID) (models.User, error)
	SearchVideos(ctx context.Context, q, typ string, collectionID *uuid.UUID, limit, offset int) ([]models.VideoListItem, int, error)
	SearchVideosOrdered(ctx context.Context, q, typ string, orderClause string, collectionID *uuid.UUID, limit, offset int) ([]models.VideoListItem, int, error)
	ContinueWatching(ctx context.Context, userID uuid.UUID, limit, offset int) ([]models.HistoryItem, int, error)
}

type tvCatalogWallSort struct {
	By    string
	Order string
}

func normalizeTVCatalogWallSort(sortBy, sortOrder string) tvCatalogWallSort {
	by := strings.TrimSpace(strings.ToLower(sortBy))
	if by != "release" {
		by = "added"
	}
	order := strings.TrimSpace(strings.ToLower(sortOrder))
	if order != "asc" {
		order = "desc"
	}
	return tvCatalogWallSort{By: by, Order: order}
}

func tvCatalogWallVideoOrderClause(sort tvCatalogWallSort) string {
	if sort.By == "release" {
		if sort.Order == "asc" {
			return "NULLIF(v.metadata->>'release_date', '')::date ASC NULLS LAST, v.created_at DESC"
		}
		return "NULLIF(v.metadata->>'release_date', '')::date DESC NULLS LAST, v.created_at DESC"
	}
	if sort.Order == "asc" {
		return "v.created_at ASC"
	}
	return "v.created_at DESC"
}

func newTVAuthSession(deviceID, deviceName string, now time.Time) (models.TvAuthSession, error) {
	pairCode, err := generateTVPairCode()
	if err != nil {
		return models.TvAuthSession{}, err
	}
	return models.TvAuthSession{
		ID:         uuid.New(),
		PairCode:   pairCode,
		DeviceID:   strings.TrimSpace(deviceID),
		DeviceName: strings.TrimSpace(deviceName),
		Platform:   "android_tv",
		Status:     "pending",
		ExpiresAt:  now.Add(tvAuthSessionTTL),
	}, nil
}

func generateTVPairCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate tv pair code: %w", err)
	}
	for i := range buf {
		buf[i] = alphabet[int(buf[i])%len(alphabet)]
	}
	return string(buf), nil
}

func buildTVQRContent(serverBaseURL string, session models.TvAuthSession) string {
	values := url.Values{}
	values.Set("session_id", session.ID.String())
	values.Set("pair_code", session.PairCode)
	values.Set("device_name", session.DeviceName)
	if strings.TrimSpace(serverBaseURL) != "" {
		values.Set("server", strings.TrimSpace(serverBaseURL))
	}
	return "cheevideos://tv-auth?" + values.Encode()
}

func (s *AppService) CreateTVAuthSession(
	ctx context.Context,
	deviceID string,
	deviceName string,
	serverBaseURL string,
) (models.TvAuthSessionCreateResult, error) {
	session, err := newTVAuthSession(deviceID, deviceName, time.Now())
	if err != nil {
		return models.TvAuthSessionCreateResult{}, err
	}
	if session.DeviceID == "" || session.DeviceName == "" {
		return models.TvAuthSessionCreateResult{}, fmt.Errorf("device id and name are required")
	}
	if err := s.repo.CreateTVAuthSession(ctx, session); err != nil {
		return models.TvAuthSessionCreateResult{}, err
	}
	return models.TvAuthSessionCreateResult{
		SessionID:           session.ID,
		PairCode:            session.PairCode,
		QRContent:           buildTVQRContent(serverBaseURL, session),
		ExpiresAt:           session.ExpiresAt,
		PollIntervalSeconds: tvAuthPollIntervalSecond,
	}, nil
}

func (s *AppService) PollTVAuthSession(ctx context.Context, sessionID uuid.UUID) (models.TvAuthSessionPollResult, error) {
	session, err := s.repo.GetTVAuthSession(ctx, sessionID)
	if err != nil {
		return models.TvAuthSessionPollResult{}, err
	}
	if session.Status == "pending" && time.Now().After(session.ExpiresAt) {
		if err := s.repo.UpdateTVAuthSessionExpired(ctx, sessionID); err != nil {
			return models.TvAuthSessionPollResult{}, err
		}
		session.Status = "expired"
	}
	result := models.TvAuthSessionPollResult{
		SessionID:  session.ID,
		Status:     session.Status,
		ExpiresAt:  session.ExpiresAt,
		DeviceName: session.DeviceName,
		PairCode:   session.PairCode,
	}
	if session.Status == "approved" && session.UserID != nil {
		result.AccessToken = session.AccessToken
		result.RefreshToken = session.RefreshToken
		result.User = &models.TvAuthUserBrief{
			UserID:   *session.UserID,
			Username: session.ApprovedUsername,
			Role:     session.ApprovedRole,
		}
	}
	return result, nil
}

func (s *AppService) ApproveTVAuthSession(
	ctx context.Context,
	sessionID uuid.UUID,
	user models.User,
	tokens models.AuthTokens,
) error {
	return s.repo.ApproveTVAuthSession(ctx, sessionID, user, tokens, time.Now())
}

func (s *AppService) DenyTVAuthSession(ctx context.Context, sessionID uuid.UUID) error {
	return s.repo.DenyTVAuthSession(ctx, sessionID)
}

func buildTVHomeVideoFromListItem(item models.VideoListItem) models.TvHomeVideoDto {
	videoType := normalizeTVSearchType(item.Type)
	return models.TvHomeVideoDto{
		ID:          item.ID.String(),
		Type:        videoType,
		Title:       item.Title,
		PosterURL:   item.ThumbnailPath,
		BackdropURL: resolveTVHomeVideoBackdropURL(item, videoType),
		VideoID:     item.ID.String(),
	}
}

func resolveTVHomeVideoBackdropURL(item models.VideoListItem, videoType string) string {
	if videoType != "av" {
		return item.ThumbnailPath
	}
	metadata := parseAVMetadata(item.Metadata)
	return firstNonBlankString(
		avMetadataString(metadata, "poster_original_path"),
		avMetadataString(metadata, "poster_url"),
		avMetadataString(metadata, "poster_path"),
		avScrapeSourceString(metadata, "poster_url"),
		avScrapeSourceString(metadata, "poster_path"),
		avMetadataString(metadata, "poster_cropped_path"),
		item.ThumbnailPath,
	)
}

func avMetadataString(metadata map[string]any, key string) string {
	return firstNonBlankString(valueAsString(metadata[key]))
}

func avScrapeSourceString(metadata map[string]any, key string) string {
	sourceName := valueAsString(metadata["scrape_source"])
	if sourceName == "" {
		return ""
	}
	sourceBlock, ok := metadata[sourceName].(map[string]any)
	if !ok {
		return ""
	}
	return firstNonBlankString(valueAsString(sourceBlock[key]))
}

func parseAVMetadata(metadata json.RawMessage) map[string]any {
	if len(metadata) == 0 {
		return nil
	}
	var values map[string]any
	if err := json.Unmarshal(metadata, &values); err != nil {
		return nil
	}
	return values
}

func valueAsString(value any) string {
	raw, ok := value.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(raw)
}

func firstNonBlankString(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func buildTVCatalogWallVideoItems(items []models.VideoListItem, videoType string) []models.TvCatalogWallItemDto {
	out := make([]models.TvCatalogWallItemDto, 0, len(items))
	for _, item := range items {
		normalizedType := normalizeTVSearchType(item.Type)
		if normalizedType == "" {
			normalizedType = normalizeTVSearchType(videoType)
		}
		out = append(out, models.TvCatalogWallItemDto{
			ID:          item.ID.String(),
			Type:        normalizedType,
			Title:       item.Title,
			PosterURL:   item.ThumbnailPath,
			BackdropURL: item.ThumbnailPath,
		})
	}
	return out
}

func buildTVCatalogWallPayload(
	page int,
	pageSize int,
	totalCount int,
	items []models.TvCatalogWallItemDto,
) models.PageResult[models.TvCatalogWallItemDto] {
	return models.PageResult[models.TvCatalogWallItemDto]{
		Items:      items,
		TotalCount: totalCount,
		Page:       page,
		PageSize:   pageSize,
	}
}

func normalizeTVSearchType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "movie":
		return "movie"
	case "av":
		return "av"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func normalizeTVHomeKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "movie":
		return "movie"
	case "av":
		return "av"
	default:
		return "movie"
	}
}

func buildTVSearchPayload(
	page int,
	pageSize int,
	movies []models.VideoListItem,
	avs []models.VideoListItem,
	total int,
) models.TvSearchPayload {
	items := make([]models.TvSearchResultDto, 0, len(movies)+len(avs))
	for _, item := range movies {
		items = append(items, models.TvSearchResultDto{
			ID:          item.ID.String(),
			Type:        "movie",
			Title:       item.Title,
			PosterURL:   item.ThumbnailPath,
			BackdropURL: item.ThumbnailPath,
		})
	}
	for _, item := range avs {
		items = append(items, models.TvSearchResultDto{
			ID:          item.ID.String(),
			Type:        "av",
			Title:       item.Title,
			PosterURL:   item.ThumbnailPath,
			BackdropURL: item.ThumbnailPath,
		})
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Type == items[j].Type {
			return items[i].Title < items[j].Title
		}
		return items[i].Type < items[j].Type
	})
	return models.TvSearchPayload{
		Items:      items,
		TotalCount: total,
		Page:       page,
		PageSize:   pageSize,
	}
}

func (s *AppService) TVSearch(ctx context.Context, q string, page, pageSize int) (models.TvSearchPayload, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	query := strings.TrimSpace(q)
	if query == "" {
		return models.TvSearchPayload{Items: []models.TvSearchResultDto{}, Page: page, PageSize: pageSize}, nil
	}

	movies, totalMovies, err := s.repo.SearchVideos(ctx, query, "movie", nil, pageSize, (page-1)*pageSize)
	if err != nil {
		return models.TvSearchPayload{}, err
	}
	avs, totalAV, err := s.repo.SearchVideos(ctx, query, "av", nil, pageSize, (page-1)*pageSize)
	if err != nil {
		return models.TvSearchPayload{}, err
	}
	return buildTVSearchPayload(page, pageSize, movies, avs, totalMovies+totalAV), nil
}

func (s *AppService) buildTVHomeContinueWatching(ctx context.Context, userID uuid.UUID, kind string) (*models.TvContinueWatchingDto, error) {
	items, _, err := s.repo.ContinueWatching(ctx, userID, 10, 0)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		itemType := normalizeTVSearchType(item.Type)
		if itemType != kind {
			continue
		}
		return &models.TvContinueWatchingDto{
			Type:            itemType,
			Title:           item.Title,
			VideoID:         item.VideoID.String(),
			PosterURL:       item.ThumbnailPath,
			BackdropURL:     item.ThumbnailPath,
			WatchSeconds:    item.WatchSeconds,
			DurationSeconds: item.Duration,
			ProgressPercent: int(item.Progress * 100),
		}, nil
	}
	return nil, nil
}

func (s *AppService) TVHome(ctx context.Context, userID uuid.UUID, q string, page, pageSize int, kindOpt ...string) (models.TvHomePayload, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	kind := "movie"
	if len(kindOpt) > 0 {
		kind = normalizeTVHomeKind(kindOpt[0])
	}
	return s.tvHomeTyped(ctx, userID, kind, page, pageSize)
}

func (s *AppService) tvHomeTyped(
	ctx context.Context,
	userID uuid.UUID,
	kind string,
	page int,
	pageSize int,
) (models.TvHomePayload, error) {
	limit := min(pageSize, 12)
	normalizedKind := normalizeTVHomeKind(kind)
	updates, _, err := s.repo.SearchVideos(ctx, "", normalizedKind, nil, limit, 0)
	if err != nil {
		return models.TvHomePayload{}, err
	}
	updateDtos := make([]models.TvHomeVideoDto, 0, len(updates))
	for _, item := range updates {
		updateDtos = append(updateDtos, buildTVHomeVideoFromListItem(item))
	}
	continueWatching, err := s.buildTVHomeContinueWatching(ctx, userID, normalizedKind)
	if err != nil {
		return models.TvHomePayload{}, err
	}
	recentWatching := []models.TvHomeVideoDto{}
	if continueWatching != nil {
		recentWatching = append(recentWatching, models.TvHomeVideoDto{
			ID:              continueWatching.VideoID,
			Type:            continueWatching.Type,
			Title:           continueWatching.Title,
			PosterURL:       continueWatching.PosterURL,
			BackdropURL:     continueWatching.BackdropURL,
			VideoID:         continueWatching.VideoID,
			ProgressPercent: continueWatching.ProgressPercent,
		})
	}
	payload := models.TvHomePayload{
		Kind:             normalizedKind,
		ContinueWatching: continueWatching,
		RecentWatching:   recentWatching,
		RecentUpdates:    updateDtos,
		Page:             page,
		PageSize:         pageSize,
	}
	if len(updateDtos) > 0 && payload.Featured == nil {
		featured := updateDtos[0]
		payload.Featured = &featured
	}
	if normalizedKind == "movie" {
		payload.Movies = updateDtos
	} else {
		payload.AV = updateDtos
	}
	return payload, nil
}

func (s *AppService) TVCatalogWall(
	ctx context.Context,
	kind string,
	page,
	pageSize int,
	sortBy string,
	sortOrder string,
) (models.PageResult[models.TvCatalogWallItemDto], error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 24
	}
	if pageSize > 100 {
		pageSize = 100
	}
	offset := (page - 1) * pageSize
	sort := normalizeTVCatalogWallSort(sortBy, sortOrder)
	normalizedKind := normalizeTVSearchType(kind)
	if normalizedKind != "movie" && normalizedKind != "av" {
		return models.PageResult[models.TvCatalogWallItemDto]{}, fmt.Errorf("unsupported tv wall kind: %s", kind)
	}
	items, total, err := s.repo.SearchVideosOrdered(ctx, "", normalizedKind, tvCatalogWallVideoOrderClause(sort), nil, pageSize, offset)
	if err != nil {
		return models.PageResult[models.TvCatalogWallItemDto]{}, err
	}
	return buildTVCatalogWallPayload(page, pageSize, total, buildTVCatalogWallVideoItems(items, normalizedKind)), nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

var _ tvAuthRepository = (*repository.VideoRepository)(nil)

func (s *AppService) TVAVCards(ctx context.Context, user uuid.UUID, filter models.TVAVFilter, page, size int) (models.PageResult[models.TvCatalogWallItemDto], error) {
	sort := normalizeTVCatalogWallSort(filter.SortBy, filter.SortOrder)
	filter.SortBy, filter.SortOrder = sort.By, sort.Order
	items, total, err := s.repo.TVAVCards(ctx, user, filter, size, (page-1)*size)
	return buildTVCatalogWallPayload(page, size, total, items), err
}
