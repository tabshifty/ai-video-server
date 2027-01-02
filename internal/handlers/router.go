package handlers

import (
	"context"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"video-server/internal/cloud"
	"video-server/internal/middleware"
	"video-server/internal/models"
	"video-server/internal/queue"
	"video-server/internal/repository"
	"video-server/internal/response"
	"video-server/internal/services"
)

type taskEnqueuer interface {
	EnqueueTranscode(queue.TranscodePayload) error
	EnqueueScrapeMovie(queue.ScrapePayload) error
	EnqueueScrapeAV(queue.ScrapePayload) error
	EnqueueScrapeRetag(queue.RetagScrapePayload) error
	EnqueueOrphanFileScan() error
}

type archiveImportService interface {
	ListBatches(ctx context.Context, page, pageSize int) ([]models.ArchiveImportBatchListItem, int, error)
	GetBatchWithFiles(ctx context.Context, batchID uuid.UUID) (models.ArchiveImportBatch, []models.ArchiveImportFileListItem, error)
	ListGroups(ctx context.Context, batchID uuid.UUID) ([]models.ArchiveImportGroup, error)
	GetFile(ctx context.Context, fileID uuid.UUID) (models.ArchiveImportFileListItem, error)
	ListArchiveImportImageFileIDs(ctx context.Context, fileID uuid.UUID) ([]uuid.UUID, error)
	UpdateArchiveImportImageFileIDs(ctx context.Context, fileID uuid.UUID, imageFileIDs []uuid.UUID) ([]uuid.UUID, error)
	UploadArchive(ctx context.Context, in services.ArchiveImportUploadInput, fileHeader *multipart.FileHeader) (models.ArchiveImportBatch, error)
	UpdateFile(ctx context.Context, fileID uuid.UUID, in services.ArchiveImportFileUpdateInput) (models.ArchiveImportFileListItem, error)
	BatchUpdateFiles(ctx context.Context, in services.ArchiveImportBatchUpdateInput) ([]models.ArchiveImportFileListItem, error)
	CreateGroup(ctx context.Context, batchID uuid.UUID, in services.ArchiveImportGroupCreateInput) (models.ArchiveImportGroup, error)
	UpdateGroup(ctx context.Context, groupID uuid.UUID, in services.ArchiveImportGroupUpdateInput) (models.ArchiveImportGroup, error)
	DeleteGroup(ctx context.Context, groupID uuid.UUID) error
	AssignFilesToGroup(ctx context.Context, groupID uuid.UUID, fileIDs []uuid.UUID) error
	RemoveFilesFromGroup(ctx context.Context, batchID uuid.UUID, fileIDs []uuid.UUID) error
	ProcessGroup(ctx context.Context, groupID uuid.UUID) ([]models.ArchiveImportFileListItem, error)
	ProcessFile(ctx context.Context, fileID uuid.UUID) (models.ArchiveImportFileListItem, error)
	ProcessAllFiles(ctx context.Context, batchID uuid.UUID) ([]models.ArchiveImportFileListItem, error)
	RetryExtract(ctx context.Context, batchID uuid.UUID, password, requestedMode string) (models.ArchiveImportBatch, error)
	ExpandNestedArchives(ctx context.Context, batchID uuid.UUID, password string) (models.ArchiveImportBatch, error)
	DeleteBatch(ctx context.Context, batchID uuid.UUID) error
}

type orphanFileScanRepository interface {
	GetOrphanFileScan(context.Context) (models.AdminOrphanFileScan, error)
	BeginOrphanFileScan(context.Context) (models.AdminOrphanFileScan, error)
	RestoreOrphanFileScan(context.Context, models.AdminOrphanFileScan) error
	DeleteOrphanFileScanFiles(context.Context, time.Time, func() (int64, error)) (int64, error)
}

// API bundles all HTTP handlers.
type API struct {
	avSubtitlesEnabled     bool
	drive                  *cloud.Drive
	driveTasks             *repository.CloudDownloadRepository
	transcode              *services.TranscodeService
	repo                   *repository.VideoRepository
	dramaPlaybackRepo      dramaPlaybackRepository
	orphanFileScanRepo     orphanFileScanRepository
	uploadSvc              *services.UploadService
	chunkUpload            *services.ChunkUploadService
	recSvc                 *services.RecommendService
	scrapeSvc              *services.ScraperService
	appSvc                 *services.AppService
	imageSvc               *services.ImageService
	subtitleSvc            *services.SubtitleService
	archiveImportSvc       archiveImportService
	archiveAssistant       *services.ArchiveAssistant
	hermesForumSvc         hermesForumService
	telegramManagementSvc  telegramManagementService
	cloudDownload          cloudDownloadService
	ingestBatches          cloudIngestBatchList
	cloudDownloadImport    cloudDownloadImportService
	cloudFileDeletion      cloudFileDeletionService
	cloudLocalFileDeletion cloudLocalFileDeletionService
	dramaImportSvc         dramaImportService
	tvAPKSvc               tvAPKService
	iptvSvc                iptvService
	enqueuer               taskEnqueuer
	logger                 *slog.Logger
	redis                  *redis.Client
	redisAddr              string
	redisPassword          string
	asynqQueue             string
	jwtSecret              string
	playSignSecret         string
	playSignTTL            time.Duration
	accessTTL              time.Duration
	refreshTTL             time.Duration
	maxVideoSize           int64
	storageRoot            string
	uploadTempDir          string
	serverLogPath          string
	adminWebDistPath       string
	enableSwagger          bool
	imageGenerationConfig  ImageGenerationConfig
	passwordVaultCipher    *services.PasswordVaultCipher
	hermesAPIToken         string
}

func NewAPI(repo *repository.VideoRepository, uploadSvc *services.UploadService, chunkUpload *services.ChunkUploadService, recSvc *services.RecommendService, scrapeSvc *services.ScraperService, appSvc *services.AppService, imageSvc *services.ImageService, subtitleSvc *services.SubtitleService, archiveImportSvc archiveImportService, hermesForumSvc hermesForumService, telegramManagementSvc telegramManagementService, enqueuer taskEnqueuer, logger *slog.Logger, redisClient *redis.Client, redisAddr, redisPassword, asynqQueue, jwtSecret, playSignSecret, hermesAPIToken string, accessTTL, refreshTTL time.Duration, maxVideoSize int64, storageRoot, uploadTempDir, serverLogPath, adminWebDistPath string, enableSwagger bool, imageGenerationConfig ImageGenerationConfig, passwordVaultCipher *services.PasswordVaultCipher) *API {
	api := &API{
		repo:                  repo,
		orphanFileScanRepo:    repo,
		uploadSvc:             uploadSvc,
		chunkUpload:           chunkUpload,
		recSvc:                recSvc,
		scrapeSvc:             scrapeSvc,
		appSvc:                appSvc,
		imageSvc:              imageSvc,
		subtitleSvc:           subtitleSvc,
		archiveImportSvc:      archiveImportSvc,
		hermesForumSvc:        hermesForumSvc,
		telegramManagementSvc: telegramManagementSvc,
		tvAPKSvc:              services.NewTVAPKService(repo, uploadTempDir, storageRoot),
		iptvSvc:               services.NewIPTVService(repo, nil),
		enqueuer:              enqueuer,
		logger:                logger,
		redis:                 redisClient,
		redisAddr:             redisAddr,
		redisPassword:         redisPassword,
		asynqQueue:            asynqQueue,
		jwtSecret:             jwtSecret,
		playSignSecret:        playSignSecret,
		playSignTTL:           10 * time.Minute,
		accessTTL:             accessTTL,
		refreshTTL:            refreshTTL,
		maxVideoSize:          maxVideoSize,
		storageRoot:           storageRoot,
		uploadTempDir:         uploadTempDir,
		serverLogPath:         serverLogPath,
		adminWebDistPath:      adminWebDistPath,
		enableSwagger:         enableSwagger,
		imageGenerationConfig: imageGenerationConfig,
		passwordVaultCipher:   passwordVaultCipher,
		hermesAPIToken:        hermesAPIToken,
	}
	if svc, ok := archiveImportSvc.(*services.ArchiveImportService); ok && svc != nil {
		api.archiveAssistant = services.NewArchiveAssistant(svc, passwordVaultCipher)
	}
	return api
}

func (a *API) Register(r *gin.Engine) {
	v1 := r.Group("/api/v1")
	registerHomeWeather(v1, services.NewHomeWeather())
	{
		hermes := v1.Group("/integrations/hermes", middleware.HermesTokenMiddleware(a.hermesAPIToken))
		{
			hermes.POST("/forum-posts/discover", a.HermesDiscoverForumPosts)
			hermes.PUT("/forum-posts/:id/inspection", a.HermesCompleteForumPostInspection)
		}
		auth := v1.Group("/auth")
		{
			auth.POST("/register", a.RegisterAuth)
			auth.POST("/login", a.LoginAuth)
			auth.POST("/refresh", a.RefreshAuth)
			auth.POST("/logout", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.LogoutAuth)
		}
		tvAuth := v1.Group("/tv-auth")
		{
			tvAuth.POST("/sessions", a.CreateTVAuthSession)
			tvAuth.GET("/sessions/:session_id", a.GetTVAuthSession)
			tvAuth.POST("/sessions/:session_id/approve", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.ApproveTVAuthSession)
			tvAuth.POST("/sessions/:session_id/deny", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.DenyTVAuthSession)
		}
		v1.GET("/tv-devices", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.ListTVDevices)
		tvRemote := v1.Group("/tv-remote", middleware.AuthMiddleware(a.jwtSecret, a.redis))
		{
			tvRemote.POST("/sessions", a.CreateTVRemoteSession)
			tvRemote.GET("/sessions/:session_id", a.GetTVRemoteSession)
			tvRemote.POST("/sessions/:session_id/previous", a.TVRemotePrevious)
			tvRemote.POST("/sessions/:session_id/next", a.TVRemoteNext)
			tvRemote.POST("/sessions/:session_id/auto-next", a.TVRemoteAutoNext)
			tvRemote.POST("/sessions/:session_id/autoplay-next", a.UpdateTVRemoteSessionAutoplayNext)
			tvRemote.GET("/devices/current/session", a.GetCurrentTVRemoteSessionForDevice)
			tvRemote.POST("/sessions/:session_id/current-index", a.UpdateTVRemoteSessionCurrentIndex)
			tvRemote.POST("/sessions/:session_id/end", a.EndTVRemoteSession)
		}
		v1.POST("/upload/check", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.UploadCheck)
		v1.POST("/upload/attach", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.UploadAttach)
		v1.POST("/upload/init", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.UploadInit)
		v1.PUT("/upload/chunk", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.UploadChunk)
		v1.POST("/upload/complete", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.UploadComplete)
		v1.DELETE("/upload/session/:id", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.UploadAbort)
		v1.POST("/upload", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.Upload)
		v1.POST("/scrape", a.Scrape)
		// 旧客户端不传 mode，继续使用匿名随机流。新版两种模式都需要按账号过滤点踩。
		feedAuth := middleware.AuthMiddleware(a.jwtSecret, a.redis)
		v1.GET("/short/random", func(c *gin.Context) {
			if c.Query("mode") != "" {
				feedAuth(c)
				return
			}
			c.Next()
		}, a.RandomShort)
		v1.GET("/short/discover", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.ShortDiscover)
		v1.POST("/tv/playback-heartbeat", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.tvPlaybackHeartbeat)
		viewer := v1.Group("/tv/series", middleware.AuthMiddleware(a.jwtSecret, a.redis))
		{
			viewer.GET("", a.viewerCatalog)
			viewer.GET("/:id", a.viewerDetail)
			viewer.POST("/:id/favorite", a.viewerFavorite)
			viewer.POST("/:id/start", a.viewerStart)
			viewer.POST("/:id/progress", a.viewerProgress)
		}
		v1.GET("/tv/home", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.TVHome)
		v1.GET("/tv/search", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.TVSearch)
		v1.GET("/tv/screensaver/images", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.TVScreensaverImages)
		movies := filmCollections{store: a.repo.MovieCollections()}
		av := filmCollections{store: a.repo.AVCollections()}
		v1.GET("/tv/movie-collections", middleware.AuthMiddleware(a.jwtSecret, a.redis), movies.directory)
		v1.GET("/tv/movie-collections/:id/videos", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.tvMovieMembers)
		v1.GET("/movie-collections/:id/cover", middleware.AuthMiddleware(a.jwtSecret, a.redis), movies.cover)
		v1.GET("/tv/av-collections", middleware.AuthMiddleware(a.jwtSecret, a.redis), av.directory)
		v1.GET("/tv/av-collections/:id/videos", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.TVAVMembers)
		v1.GET("/av-collections/:id/cover", middleware.AuthMiddleware(a.jwtSecret, a.redis), av.cover)
		v1.GET("/tv/catalog", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.TVCatalogWall)
		v1.GET("/tv/iptv/channels", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.TVIPTVChannels)
		v1.GET("/image-collections", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.AppImageCollections)
		v1.GET("/image-collections/:id", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.AppImageCollectionDetail)
		v1.GET("/short/collections", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.AppShortCollections)
		v1.GET("/images/:id/view", a.AppImageView)
		v1.GET("/actors/:id", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.ActorDetail)
		v1.GET("/actors/:id/avatar", a.ActorAvatar)
		v1.GET("/recommend", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.Recommend)
		v1.POST("/actions", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.RecordAction)
		v1.GET("/videos/:id", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.VideoDetail)
		v1.GET("/videos/:id/av-images/:image", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.AVImage)
		v1.GET("/videos/:id/cloud/:part", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.cloudVideoPart)
		v1.HEAD("/videos/:id/cloud/:part", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.cloudVideoPart)
		v1.GET("/videos/:id/source", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.VideoSource)
		v1.GET("/videos/:id/source/signed", a.VideoSourceSigned)
		v1.GET("/videos/:id/thumbnail", a.VideoThumbnail)
		v1.GET("/dramas/:id/cover", a.DramaCover)
		v1.GET("/dramas", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.ListPlayableDramas)
		v1.GET("/dramas/:id", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.PlayableDramaDetail)
		v1.POST("/dramas/:id/progress", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.SaveDramaProgress)
		v1.GET("/videos/:id/subtitles/:subtitle_id/file", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.VideoSubtitleFile)
		v1.POST("/playback-errors", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.RecordPlaybackError)
		v1.POST("/history", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.RecordHistory)
		v1.GET("/history/continue", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.ContinueHistory)
		v1.DELETE("/history/:video_id", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.DeleteHistory)
		v1.POST("/videos/:id/like", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.ToggleLike)
		v1.POST("/videos/:id/favorite", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.ToggleFavorite)
		v1.POST("/videos/:id/dislike", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.ToggleDislike)
		v1.GET("/search", a.Search)
		v1.GET("/user/profile", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.UserProfile)
		v1.PUT("/user/profile", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.UpdateUserProfile)
		v1.GET("/user/uploaded-videos", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.UploadedVideos)
		v1.GET("/user/liked-videos", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.LikedVideos)
		v1.GET("/user/favorited-videos", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.FavoritedVideos)
		v1.GET("/tv-app/releases", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.TVAppFamilyReleases)
		v1.GET("/tv-app/releases/:id/download/:abi", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.TVAppDownloadAPK)
		v1.GET("/app/releases", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.TVAppFamilyReleases)
		v1.GET("/app/releases/:id/download/:abi", middleware.AuthMiddleware(a.jwtSecret, a.redis), a.TVAppDownloadAPK)

		admin := v1.Group("/admin", middleware.AuthMiddleware(a.jwtSecret, a.redis), middleware.AdminRequired())
		{
			admin.GET("/events/ws", a.AdminEventsStream)
			admin.GET("/stats", a.AdminStats)
			admin.GET("/upload/limits", func(c *gin.Context) {
				ok(c, gin.H{"max_video_bytes": a.maxVideoSize})
			})
			admin.GET("/telegram/status", a.AdminTelegramStatus)
			admin.POST("/telegram/confirmations", a.AdminTelegramIssueConfirmation)
			admin.POST("/telegram/authorizations/phone", a.AdminTelegramStartPhoneAuthorization)
			admin.POST("/telegram/authorizations/qr", a.AdminTelegramStartQRAuthorization)
			admin.GET("/telegram/authorizations/:id", a.AdminTelegramAuthorization)
			admin.POST("/telegram/authorizations/:id/code", a.AdminTelegramSubmitAuthorizationCode)
			admin.POST("/telegram/authorizations/:id/password", a.AdminTelegramSubmitAuthorizationPassword)
			admin.POST("/telegram/authorizations/:id/cancel", a.AdminTelegramCancelAuthorization)
			admin.POST("/telegram/sources/preview", a.AdminTelegramPreviewSource)
			admin.POST("/telegram/sources/confirm", a.AdminTelegramConfirmSource)
			admin.GET("/telegram/sources", a.AdminTelegramManagementSources)
			admin.POST("/telegram/sources/:id/pause", a.AdminTelegramManagementPauseSource)
			admin.POST("/telegram/sources/:id/resume", a.AdminTelegramManagementResumeSource)
			admin.POST("/telegram/sources/:id/recover", a.AdminTelegramManagementRecoverSource)
			admin.POST("/telegram/sources/:id/backfill", a.AdminTelegramManagementStartBackfill)
			admin.GET("/telegram/sources/:id/progress", a.AdminTelegramManagementProgress)
			admin.GET("/telegram/audits", a.AdminTelegramAudits)
			admin.GET("/forum-posts", a.AdminForumPosts)
			admin.GET("/iptv/playlist", a.AdminIPTVPlaylist)
			admin.POST("/iptv/playlist/upload", a.AdminIPTVUploadPlaylist)
			admin.PUT("/iptv/playlist/source", a.AdminIPTVSaveSource)
			admin.POST("/iptv/playlist/refresh", a.AdminIPTVRefreshPlaylist)
			admin.GET("/tv-app/releases", a.AdminTVAppReleases)
			admin.GET("/tv-app/releases/:id", a.AdminTVAppReleaseDetail)
			admin.POST("/tv-app/releases/upload", a.AdminUploadTVAppAPK)
			admin.PUT("/tv-app/releases/:id", a.AdminUpdateTVAppRelease)
			admin.POST("/tv-app/releases/:id/publish", a.AdminPublishTVAppRelease)
			admin.POST("/tv-app/releases/:id/offline", a.AdminOfflineTVAppRelease)
			admin.POST("/tv-app/releases/:id/restore", a.AdminRestoreTVAppRelease)
			admin.DELETE("/tv-app/releases/:id", a.AdminDeleteTVAppReleaseDraft)
			admin.GET("/tv-app/releases/:id/download/:abi", a.AdminDownloadTVAppAPK)
			admin.POST("/cloud-downloads/:id/drama-import", a.AdminCreateDramaImport)
			admin.GET("/cloud-downloads/:id/drama-import", a.AdminDramaImportByTask)
			admin.GET("/cloud-downloads/:id/drama-import/preview", a.AdminPreviewDramaImport)
			admin.GET("/drama-imports/:id", a.AdminDramaImportBatch)
			a.registerTVBatches(admin)
			a.registerTVMetadata(v1, admin)
			admin.GET("/cloud-guard", a.cloudGuard)
			admin.POST("/cloud-guard", a.setCloudGuard)
			admin.GET("/tv/skip-guard", a.adminTVSkipGuard)
			admin.POST("/tv/skip-guard", a.saveTVSkipGuard)
			admin.POST("/tv/skip-guard/resume", a.resumeTVSkip)
			admin.GET("/tv/series", a.adminSeriesList)
			admin.POST("/tv/series", a.adminCreateSeries)
			admin.GET("/tv/series/:id", a.adminSeriesDetail)
			admin.GET("/tv/series/:id/skip", a.adminTVSkip)
			admin.POST("/tv/series/:id/skip", a.adminChangeTVSkip)
			admin.POST("/tv/series/:id/episodes", a.adminSaveEpisode)
			a.registerTVImports(admin)
			admin.GET("/dramas", a.AdminListDramas)
			admin.POST("/dramas", a.AdminCreateDrama)
			admin.GET("/dramas/:id", a.AdminDramaDetail)
			admin.PUT("/dramas/:id", a.AdminUpdateDrama)
			admin.DELETE("/dramas/:id", a.AdminDeleteDrama)
			admin.POST("/dramas/:id/cover", a.AdminUploadDramaCover)
			admin.PATCH("/dramas/:id/episodes/:video_id", a.AdminUpdateDramaEpisode)
			admin.DELETE("/dramas/:id/episodes/:video_id", a.AdminDeleteDramaEpisode)
			admin.POST("/dramas/:id/episodes/compact", a.AdminCompactDramaEpisodes)
			admin.GET("/videos", a.AdminVideos)
			admin.GET("/short-videos/pending-delete", a.AdminPendingDeleteShortVideos)
			admin.GET("/video-tags", a.AdminVideoTags)
			admin.GET("/video-tags/popular", a.AdminPopularVideoTags)
			admin.POST("/videos/batch-delete", a.AdminBatchDeleteVideos)
			admin.PUT("/videos/batch-update", a.AdminBatchUpdateVideos)
			admin.POST("/videos/:id/pending-delete", a.AdminMarkShortVideoPendingDelete)
			admin.POST("/videos/:id/pending-delete/keep", a.AdminKeepPendingDeleteShortVideo)
			admin.GET("/videos/:id", a.AdminVideoDetail)
			admin.GET("/av-subtitles", a.AdminAVSubtitleJobs)
			admin.POST("/av-subtitles", a.AdminEnqueueAVSubtitles)
			admin.POST("/av-subtitles/:id/cancel", a.AdminCancelAVSubtitle)
			admin.GET("/videos/:id/subtitles", a.AdminVideoSubtitles)
			admin.POST("/videos/:id/subtitles/cloud", a.AdminCloudSubtitles)
			admin.POST("/videos/:id/subtitles/upload", a.AdminUploadVideoSubtitle)
			admin.POST("/videos/:id/subtitles/scan", a.AdminRescanVideoSubtitles)
			admin.PUT("/videos/:id/subtitles/:subtitle_id", a.AdminUpdateVideoSubtitle)
			admin.DELETE("/videos/:id/subtitles/:subtitle_id", a.AdminDeleteVideoSubtitle)
			admin.GET("/videos/:id/play-url", a.AdminVideoPlayURL)
			admin.POST("/videos/:id/thumbnail/capture", a.AdminCaptureVideoThumbnail)
			admin.PUT("/videos/:id", a.AdminUpdateVideo)
			admin.DELETE("/videos/:id", a.AdminDeleteVideo)
			admin.POST("/videos/:id/retranscode", a.AdminRetranscodeVideo)
			admin.GET("/videos/:id/storage-optimization", a.AdminStorageOptimization)
			admin.POST("/videos/:id/storage-optimization", a.AdminStorageOptimization)
			admin.GET("/videos/:id/rotation", a.AdminVideoRotation)
			admin.POST("/videos/:id/rotation/preview", a.AdminPreviewVideoRotation)
			admin.POST("/videos/:id/rotation", a.AdminSubmitVideoRotation)
			admin.GET("/video-rotation-selection", a.AdminRotationSelection)
			admin.GET("/video-rotation-batches", a.AdminRecentRotationBatches)
			admin.POST("/video-rotation-batches", a.AdminCreateRotationBatch)
			admin.GET("/video-rotation-batches/:id", a.AdminRotationBatchDetail)
			admin.DELETE("/video-rotation-batches/:id", a.AdminDeleteRotationBatchDraft)
			admin.POST("/video-rotation-batches/:id/confirm", a.AdminConfirmRotationBatch)
			admin.POST("/video-rotation-batches/:id/stop", a.AdminStopRotationBatch)
			admin.GET("/users", a.AdminUsers)
			admin.POST("/users", a.AdminCreateUser)
			admin.PUT("/users/:id/role", a.AdminUpdateUserRole)
			admin.GET("/actors", a.AdminActors)
			admin.POST("/actors", a.AdminCreateActor)
			admin.POST("/actors/scrape/preview", a.AdminActorScrapePreview)
			admin.PUT("/actors/:id", a.AdminUpdateActor)
			movies.registerAdmin(admin.Group("/movie-collections"))
			av.registerAdmin(admin.Group("/av-collections"))
			admin.GET("/collections", a.AdminCollections)
			admin.POST("/collections", a.AdminCreateCollection)
			admin.POST("/collections/cleanup-empty/preview", a.AdminPreviewEmptyCollections)
			admin.POST("/collections/cleanup-empty", a.AdminCleanupEmptyCollections)
			admin.PUT("/collections/:id", a.AdminUpdateCollection)
			admin.DELETE("/collections/:id", a.AdminDeleteCollection)
			admin.POST("/images/upload", a.AdminUploadImages)
			admin.POST("/images/check", a.AdminImageCheck)
			admin.GET("/images", a.AdminImages)
			admin.GET("/images/:id", a.AdminImageDetail)
			admin.PUT("/images/:id", a.AdminUpdateImage)
			admin.DELETE("/images/:id", a.AdminDeleteImage)
			admin.GET("/images/:id/view", a.AdminImageView)
			admin.GET("/image-generation/status", a.AdminImageGenerationStatus)
			admin.POST("/image-generation/generate", a.AdminImageGenerate)
			admin.GET("/image-collections", a.AdminImageCollections)
			admin.POST("/image-collections", a.AdminCreateImageCollection)
			admin.POST("/image-collections/cleanup-empty/preview", a.AdminPreviewEmptyImageCollections)
			admin.POST("/image-collections/cleanup-empty", a.AdminCleanupEmptyImageCollections)
			admin.PUT("/image-collections/:id", a.AdminUpdateImageCollection)
			admin.DELETE("/image-collections/:id", a.AdminDeleteImageCollection)
			a.registerArchiveAssistant(admin)
			admin.GET("/archive-import/batches/:id/workspace", a.AdminArchiveWorkspace)
			admin.PUT("/archive-import/batches/:id/workspace", a.AdminSaveArchiveWorkspace)
			admin.POST("/archive-import/batches/:id/workspace/submit", a.AdminSubmitArchiveWorkspace)
			admin.POST("/archive-import/batches/:id/workspace/batch-preview", a.AdminPreviewArchiveFolders)
			admin.POST("/archive-import/batches/:id/workspace/generate-groups", a.AdminGenerateArchiveWorkspaceGroups)
			admin.GET("/archive-import/batches", a.AdminArchiveImportBatches)
			admin.POST("/archive-import/upload", a.AdminUploadArchiveImport)
			admin.GET("/archive-import/batches/:id", a.AdminArchiveImportBatchDetail)
			admin.POST("/archive-import/batches/:id/groups", a.legacyArchiveWorkspaceGuard("batch"), a.AdminCreateArchiveImportGroup)
			admin.POST("/archive-import/batches/:id/groups/remove-files", a.legacyArchiveWorkspaceGuard("batch"), a.AdminRemoveArchiveImportFilesFromGroup)
			admin.DELETE("/archive-import/batches/:id", a.AdminDeleteArchiveImportBatch)
			admin.PUT("/archive-import/groups/:id", a.legacyArchiveWorkspaceGuard("group"), a.AdminUpdateArchiveImportGroup)
			admin.DELETE("/archive-import/groups/:id", a.legacyArchiveWorkspaceGuard("group"), a.AdminDeleteArchiveImportGroup)
			admin.POST("/archive-import/groups/:id/files", a.legacyArchiveWorkspaceGuard("group"), a.AdminAssignArchiveImportFilesToGroup)
			admin.POST("/archive-import/groups/:id/process", a.legacyArchiveWorkspaceGuard("group"), a.AdminProcessArchiveImportGroup)
			admin.PUT("/archive-import/files/batch-update", a.legacyArchiveWorkspaceGuard("targets"), a.AdminBatchUpdateArchiveImportFiles)
			admin.GET("/archive-import/files/:id", a.AdminArchiveImportFileDetail)
			admin.GET("/archive-import/files/:id/images", a.AdminArchiveImportFileImages)
			admin.PUT("/archive-import/files/:id", a.legacyArchiveWorkspaceGuard("file"), a.AdminUpdateArchiveImportFile)
			admin.PUT("/archive-import/files/:id/images", a.legacyArchiveWorkspaceGuard("file"), a.AdminUpdateArchiveImportFileImages)
			admin.POST("/archive-import/files/:id/process", a.legacyArchiveWorkspaceGuard("file"), a.AdminProcessArchiveImportFile)
			admin.POST("/archive-import/batches/:id/process", a.legacyArchiveWorkspaceGuard("batch"), a.AdminProcessArchiveImportBatch)
			admin.GET("/archive-import/batches/:id/progress", a.AdminArchiveProgress)
			admin.POST("/archive-import/batches/:id/cancel-extract", a.AdminCancelArchiveExtract)
			admin.POST("/archive-import/batches/:id/retry-extract", a.AdminRetryArchiveImportExtract)
			admin.POST("/archive-import/batches/:id/expand-nested", a.AdminExpandArchiveImportNestedArchives)
			admin.GET("/tasks", a.AdminTasks)
			admin.GET("/tasks/overview", taskOverview(a.repo))
			admin.POST("/tasks/:id/retry", a.AdminRetryTranscode)
			// Keep the routes registered when the feature is off so every
			// endpoint returns the same 503 envelope instead of a raw 404.
			a.registerLTX(admin)
			admin.GET("/cloud-drive/files", a.driveBrowse)
			admin.POST("/cloud-drive/recycle", a.driveRecycle)
			admin.POST("/cloud-drive/magnets", a.driveMagnetCreate)
			admin.GET("/cloud-drive/magnets/:id", a.driveMagnetStatus)
			admin.POST("/cloud-drive/magnet-batches", a.driveMagnetBatchCreate)
			admin.GET("/cloud-drive/magnet-batches/:id", a.driveMagnetBatch)
			admin.POST("/cloud-drive/magnets/:id/rescan", a.driveMagnetRescan)
			admin.POST("/cloud-drive/magnet-files/:id/import", a.driveMagnetImport)
			admin.GET("/cloud-drive/folders", a.driveFolders)
			admin.POST("/cloud-drive/folders", a.driveCreateFolder)
			admin.GET("/cloud-drive/preview/:token/:part", a.drivePreview)
			admin.POST("/cloud-drive/import", a.driveImport)
			admin.POST("/cloud-drive/short-ingest-batches", a.driveShortIngest)
			admin.POST("/cloud-drive/bind", a.driveBind)
			admin.POST("/cloud-drive/videos/:id/cover", a.cloudCover)
			admin.POST("/cloud-drive/videos/:id/localize", a.localizeVideo)
			admin.GET("/cloud-downloads", a.AdminCloudDownloadList)
			admin.POST("/cloud-downloads", a.AdminCloudDownloadCreate)
			admin.POST("/cloud-downloads/status", a.AdminCloudDownloadStatuses)
			admin.POST("/cloud-downloads/batch", a.AdminCloudDownloadBatchCreate)
			admin.POST("/cloud-downloads/batch/archive", a.AdminCloudDownloadArchive)
			admin.POST("/cloud-downloads/ingest-batches", a.AdminCloudDownloadIngestBatchCreate)
			admin.GET("/cloud-downloads/ingest-batches", a.AdminCloudDownloadIngestBatchList)
			admin.POST("/cloud-downloads/:id/retry", a.AdminCloudDownloadRetry)
			admin.POST("/cloud-downloads/:id/redownload", a.AdminCloudDownloadRedownload)
			admin.POST("/cloud-downloads/:id/retry-force", a.AdminCloudDownloadForceRetry)
			admin.GET("/cloud-downloads/:id/import", a.AdminCloudDownloadImportTask)
			admin.POST("/cloud-downloads/:id/import/preview", a.AdminCloudDownloadImportPreview)
			admin.POST("/cloud-downloads/:id/import", a.AdminCloudDownloadImport)
			admin.POST("/cloud-downloads/:id/cloud-file/delete", a.AdminCloudDownloadDeleteCloudFile)
			admin.POST("/cloud-downloads/batch/cloud-file-delete", a.AdminCloudDownloadBatchDeleteCloudFile)
			admin.GET("/cloud-downloads/:id/local-file", a.AdminCloudDownloadLocalFilePreview)
			admin.POST("/cloud-downloads/:id/local-file/delete", a.AdminCloudDownloadDeleteLocalFile)
			admin.GET("/cloud-downloads/browser", a.AdminCloudDownloadBrowser)
			admin.GET("/cloud-downloads/login-qr", a.AdminCloudDownloadLoginQR)
			admin.POST("/system/orphan-files/scan", a.AdminStartOrphanFileScan)
			admin.GET("/system/orphan-files/latest", a.AdminLatestOrphanFileScan)
			admin.DELETE("/system/orphan-files/latest", a.AdminDeleteLatestOrphanFileScan)
			admin.GET("/password-vault", a.AdminPasswordVaultEntries)
			admin.POST("/password-vault", a.AdminCreatePasswordVaultEntry)
			admin.PUT("/password-vault/:id", a.AdminUpdatePasswordVaultEntry)
			admin.DELETE("/password-vault/:id", a.AdminDeletePasswordVaultEntry)
			admin.GET("/password-vault/:id/password", a.AdminPasswordVaultPassword)
			admin.GET("/system/cleanup/preview", a.AdminPreviewSystemCleanup)
			admin.POST("/system/cleanup", a.AdminSystemCleanup)
			admin.GET("/playback-errors", a.PlaybackErrors)
			admin.GET("/system/logs", a.AdminSystemLogs)
			a.registerMovieScrape(admin)
			admin.POST("/scrape/preview", a.AdminScrapePreview)
			admin.PUT("/scrape/confirm", a.AdminScrapeConfirm)
			admin.PUT("/scrape/skip", a.AdminScrapeSkip)
			admin.GET("/av-scrape/profiles/:id", a.AVProfile)
			admin.POST("/av-scrape/profiles/:id", a.AVProfile)
			admin.GET("/av-scrape/jobs", a.AVJobs)
			admin.POST("/av-scrape/jobs", a.AVJobs)
			admin.GET("/av-scrape/poster/:key", func(c *gin.Context) {
				data, err := a.scrapeSvc.AVPreviewPoster(c.Request.Context(), c.Param("key"))
				if err != nil {
					c.Status(404)
					return
				}
				c.Data(200, "image/jpeg", data)
			})
			admin.GET("/av-scrape/session/:site", a.AdminAVSession)
			admin.PUT("/av-scrape/session/:site", a.AdminAVSession)
			admin.DELETE("/av-scrape/session/:site", a.AdminAVSession)
			admin.POST("/av-scrape/session/:site/check", a.AdminAVSession)
			admin.POST("/av-scrape/fc2/check", a.AdminCheckFC2Sources)
			admin.POST("/av-scrape/samples/:site", func(c *gin.Context) {
				results, err := a.scrapeSvc.CheckAVSamples(c.Request.Context(), c.Param("site"))
				if err != nil {
					bad(c, err.Error())
					return
				}
				ok(c, results)
			})
			admin.GET("/av-scrape/check", func(c *gin.Context) { ok(c, a.scrapeSvc.CheckAVSite(c.Request.Context(), c.Query("site"))) })
			admin.POST("/av-scrape/recognize", func(c *gin.Context) {
				var req struct{ Filename string }
				if c.ShouldBindJSON(&req) != nil {
					bad(c, "文件名无效")
					return
				}
				ok(c, gin.H{"code": services.RecognizeAVCode(req.Filename), "original_code": services.OriginalAVCode(req.Filename)})
			})
			admin.GET("/av-scrape/config", a.AdminAVScrapeConfig)
			admin.PUT("/av-scrape/config", a.AdminAVScrapeConfig)
			admin.POST("/av-scrape/preview", a.AdminAVScrapePreview)
			admin.PUT("/av-scrape/confirm", a.AdminAVScrapeConfirm)
		}
	}
	if a.enableSwagger {
		r.GET("/swagger/index.html", func(c *gin.Context) {
			c.File("docs/swagger/index.html")
		})
		r.GET("/swagger/openapi.json", func(c *gin.Context) {
			c.File("docs/swagger/openapi.json")
		})
	}
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	})

	mountTVAppFamilyPage(r)

	// Serve built admin frontend from Go server at /admin.
	mountAdminStatic(r, a.adminWebDistPath)
}

const (
	adminIndexCacheControl        = "no-store"
	adminAssetCacheControl        = "public, max-age=31536000, immutable"
	adminMapDataCacheControl      = "public, max-age=0, must-revalidate"
	adminMissingAssetCacheControl = "no-store"
)

// mountAdminStatic mounts /admin and /admin/assets when adminDist points to a real directory.
// Path is taken as-is (caller decides absolute vs relative) per [[家用部署机绝对路径契约]].
func mountAdminStatic(r *gin.Engine, adminDist string) {
	if adminDist == "" {
		return
	}
	st, err := os.Stat(adminDist)
	if err != nil || !st.IsDir() {
		return
	}
	assetsDir := filepath.Join(adminDist, "assets")
	serveAdminAsset := func(c *gin.Context) {
		assetPath, ok := resolveAdminAssetPath(assetsDir, c.Param("filepath"))
		if !ok {
			serveMissingAdminAsset(c)
			return
		}
		st, err := os.Stat(assetPath)
		if err != nil || st.IsDir() {
			serveMissingAdminAsset(c)
			return
		}
		c.Header("Cache-Control", adminAssetCacheControl)
		c.File(assetPath)
	}
	r.GET("/admin/assets/*filepath", serveAdminAsset)
	r.HEAD("/admin/assets/*filepath", serveAdminAsset)
	mapDataDir := filepath.Join(adminDist, "china-map")
	serveAdminMapData := func(c *gin.Context) {
		mapDataPath, ok := resolveAdminAssetPath(mapDataDir, c.Param("filepath"))
		if !ok {
			serveMissingAdminAsset(c)
			return
		}
		extension := strings.ToLower(filepath.Ext(mapDataPath))
		if extension != ".json" && extension != ".geojson" {
			serveMissingAdminAsset(c)
			return
		}
		st, err := os.Stat(mapDataPath)
		if err != nil || st.IsDir() {
			serveMissingAdminAsset(c)
			return
		}
		c.Header("Cache-Control", adminMapDataCacheControl)
		if extension == ".geojson" {
			c.Header("Content-Type", "application/geo+json")
		} else {
			c.Header("Content-Type", "application/json")
		}
		c.File(mapDataPath)
	}
	r.GET("/admin/china-map/*filepath", serveAdminMapData)
	r.HEAD("/admin/china-map/*filepath", serveAdminMapData)
	serveAdminIndex := func(c *gin.Context) {
		c.Header("Cache-Control", adminIndexCacheControl)
		c.File(filepath.Join(adminDist, "index.html"))
	}
	r.GET("/admin", serveAdminIndex)
	r.HEAD("/admin", serveAdminIndex)
	r.GET("/admin/", serveAdminIndex)
	r.HEAD("/admin/", serveAdminIndex)
	r.NoRoute(func(c *gin.Context) {
		reqPath := strings.TrimSpace(c.Request.URL.Path)
		if strings.HasPrefix(reqPath, "/admin/assets/") || strings.HasPrefix(reqPath, "/admin/china-map/") {
			serveMissingAdminAsset(c)
			return
		}
		if strings.HasPrefix(reqPath, "/admin/") {
			serveAdminIndex(c)
			return
		}
		c.String(http.StatusNotFound, "404 page not found")
	})
}

func serveMissingAdminAsset(c *gin.Context) {
	c.Header("Cache-Control", adminMissingAssetCacheControl)
	c.String(http.StatusNotFound, "404 page not found")
}

func resolveAdminAssetPath(baseDir, rawPath string) (string, bool) {
	rel := strings.TrimPrefix(strings.TrimSpace(rawPath), "/")
	if rel == "" {
		return "", false
	}
	rel = filepath.Clean(rel)
	if rel == "." || filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", false
	}
	target := filepath.Join(baseDir, rel)
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", false
	}
	if absTarget != absBase && !strings.HasPrefix(absTarget, absBase+string(os.PathSeparator)) {
		return "", false
	}
	return target, true
}

func parsePage(raw string, fallback int) int {
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func parsePageSize(raw string, fallback int) int {
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return fallback
	}
	if v > 100 {
		return 100
	}
	return v
}

func parseTags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		t := strings.TrimSpace(part)
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func parseUUID(raw string) (uuid.UUID, bool) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func parseUUIDCSV(raw string) ([]uuid.UUID, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	return parseUUIDStrings(strings.Split(trimmed, ","))
}

func parseInt64(raw string) (int64, bool) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value <= 0 {
		return 0, false
	}
	return value, true
}

func ok(c *gin.Context, data any) {
	response.JSON(c, 0, "", data)
}

func bad(c *gin.Context, msg string) {
	response.Error(c, 1, msg)
}
