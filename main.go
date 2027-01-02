package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/redis/go-redis/v9"

	"video-server/internal/cloud"
	"video-server/internal/config"
	"video-server/internal/database"
	"video-server/internal/forumdownload"
	"video-server/internal/handlers"
	"video-server/internal/models"
	"video-server/internal/queue"
	"video-server/internal/repository"
	"video-server/internal/services"
	"video-server/internal/telegram"
)

//go:generate go run ./cmd/gen-openapi

// @title Video Server API
// @version 1.0
// @description API documentation for video-server.
// @BasePath /api/v1
// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization

func main() {
	if envFile := os.Getenv("ENV_FILE"); envFile != "" {
		_ = godotenv.Overload(envFile)
	} else {
		_ = godotenv.Load()
	}
	modeFlag := flag.String("mode", "", "run mode: server|worker|archive-audit")
	auditList := flag.Bool("audit-list", false, "只读巡检时列出待复核的视频目录编号和大小")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config failed", "error", err)
		os.Exit(1)
	}
	mode := cfg.Mode
	if *modeFlag != "" {
		mode = *modeFlag
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	services.FollowLogRotation(ctx, mode, cfg.ServerLogPath)

	pool, err := database.NewPostgres(ctx, cfg.PostgresDSN)
	if err != nil {
		logger.Error("connect postgres failed", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if mode == "archive-audit" {
		auditCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		entries, err := services.AuditArchiveSources(auditCtx, pool, cfg.StorageRoot)
		cancel()
		if err != nil {
			logger.Error("源文件只读巡检未完成", "error", err)
			os.Exit(1)
		}
		var size int64
		for _, entry := range entries {
			size += entry.Size
			if *auditList {
				logger.Info("源文件待复核", "owner", entry.Owner, "bytes", entry.Size)
			}
		}
		logger.Info("源文件只读巡检完成", "count", len(entries), "bytes", size)
		return
	}

	repo := repository.NewVideoRepository(pool)
	transSvc := services.NewTranscodeService(cfg.StorageRoot)
	transSvc.Legacy = cfg.LegacyTranscode
	transSvc.ExtraHEVC = map[string]bool{}
	for _, typ := range strings.Split(cfg.HEVCTypes, ",") {
		typ = strings.TrimSpace(typ)
		if typ == "short" || typ == "av" || typ == "drama" {
			transSvc.ExtraHEVC[typ] = true
		}
	}

	switch mode {
	case "server":
		if err := runServer(cfg, pool, repo, transSvc, logger); err != nil {
			logger.Error("server stopped with error", "error", err)
			os.Exit(1)
		}
	case "worker":
		if err := runWorker(cfg, repo, transSvc, logger); err != nil {
			logger.Error("worker stopped with error", "error", err)
			os.Exit(1)
		}
	default:
		logger.Error("invalid mode", "mode", mode)
		os.Exit(1)
	}
}

type archiveImportQueueAdapter struct {
	enqueuer *queue.Enqueuer
}

func (a archiveImportQueueAdapter) EnqueueTranscode(videoID, inputPath, outputDir, targetFormat string, force bool) error {
	if a.enqueuer == nil {
		return fmt.Errorf("queue enqueuer unavailable")
	}
	return a.enqueuer.EnqueueTranscode(queue.TranscodePayload{
		VideoID:      videoID,
		InputPath:    inputPath,
		OutputDir:    outputDir,
		TargetFormat: targetFormat,
		Force:        force,
	})
}

func (a archiveImportQueueAdapter) EnqueueScrapeMovie(videoID, filePath, filename string) error {
	if a.enqueuer == nil {
		return fmt.Errorf("queue enqueuer unavailable")
	}
	return a.enqueuer.EnqueueScrapeMovie(queue.ScrapePayload{
		VideoID:  videoID,
		FilePath: filePath,
		Filename: filename,
		Type:     "movie",
	})
}

func (a archiveImportQueueAdapter) EnqueueArchiveWorkspace(id uuid.UUID) error {
	if a.enqueuer == nil {
		return fmt.Errorf("queue enqueuer unavailable")
	}
	return a.enqueuer.EnqueueArchiveWorkspace(id)
}

func (a archiveImportQueueAdapter) EnqueueArchiveExtract(batchID uuid.UUID, password string, attempt uuid.UUID) error {
	if a.enqueuer == nil {
		return fmt.Errorf("queue enqueuer unavailable")
	}
	return a.enqueuer.EnqueueArchiveExtract(queue.ArchiveExtractPayload{
		BatchID:  batchID.String(),
		Attempt:  attempt.String(),
		Password: password,
	})
}

func (a archiveImportQueueAdapter) ArchiveTaskAlive(attempt uuid.UUID) (bool, error) {
	return a.enqueuer.ArchiveTaskAlive(attempt)
}

type dramaImportQueueAdapter struct {
	enqueuer *queue.Enqueuer
}

func (a dramaImportQueueAdapter) EnqueueTranscode(videoID, inputPath, outputDir, targetFormat string, force bool) error {
	if a.enqueuer == nil {
		return fmt.Errorf("queue enqueuer unavailable")
	}
	return a.enqueuer.EnqueueTranscode(queue.TranscodePayload{
		VideoID:      videoID,
		InputPath:    inputPath,
		OutputDir:    outputDir,
		TargetFormat: targetFormat,
		Force:        force,
	})
}

func (a dramaImportQueueAdapter) EnqueueDramaImport(batchID uuid.UUID, password string) error {
	if a.enqueuer == nil {
		return fmt.Errorf("queue enqueuer unavailable")
	}
	return a.enqueuer.EnqueueDramaImport(batchID, password)
}

func (a archiveImportQueueAdapter) EnqueueCloudIngest(importID int64, attempt int, input models.CloudDownloadImportInput) error {
	if a.enqueuer == nil {
		return fmt.Errorf("queue enqueuer unavailable")
	}
	return a.enqueuer.EnqueueCloudIngest(importID, attempt, input)
}

func (a archiveImportQueueAdapter) EnqueueScrapeAV(videoID, filePath, filename string) error {
	if a.enqueuer == nil {
		return fmt.Errorf("queue enqueuer unavailable")
	}
	return a.enqueuer.EnqueueScrapeAV(queue.ScrapePayload{
		VideoID:  videoID,
		FilePath: filePath,
		Filename: filename,
		Type:     "av",
	})
}

type avScraperConfigurer interface {
	ConfigureAVScraperConfig(services.AVScraperConfig)
}

func buildAVScraperConfig(cfg config.Config) services.AVScraperConfig {
	return services.AVScraperConfig{
		BaseURL:           cfg.AVScraperBaseURL,
		UserAgent:         cfg.AVScraperUserAgent,
		Timeout:           cfg.AVScraperTimeout,
		SiteURLs:          cfg.AVSiteURLs,
		JavDBCookie:       cfg.AVScraperJavDBCookie,
		JavBusCookie:      cfg.AVScraperJavBusCookie,
		StashDBAPIKey:     cfg.AVScraperStashDBAPIKey,
		ThePornDBAPIToken: cfg.AVScraperThePornDBAPIToken,
		ThePornDBNoHash:   cfg.AVScraperThePornDBNoHash,
	}
}

func configureAVScraper(scrapeSvc avScraperConfigurer, cfg config.Config) {
	scrapeSvc.ConfigureAVScraperConfig(buildAVScraperConfig(cfg))
}

type contentTranslationConfigurer interface {
	ConfigureContentTranslation(services.TranslationConfig)
}

func buildTranslationConfig(cfg config.Config) services.TranslationConfig {
	return services.TranslationConfig{
		APIURL:      cfg.TranslationAPIURL,
		APIKey:      cfg.TranslationAPIKey,
		Model:       cfg.TranslationModel,
		Timeout:     cfg.TranslationTimeout,
		LongTimeout: cfg.TranslationLongTimeout,
	}
}

func configureContentTranslation(scrapeSvc contentTranslationConfigurer, cfg config.Config) {
	scrapeSvc.ConfigureContentTranslation(buildTranslationConfig(cfg))
}

func runServer(cfg config.Config, pool *pgxpool.Pool, repo *repository.VideoRepository, transSvc *services.TranscodeService, logger *slog.Logger) error {
	enqueuer := queue.NewEnqueuer(cfg.RedisAddr, cfg.RedisPassword, cfg.AsynqQueue, cfg.CloudDownloadQueue, cfg.CloudIngestQueue, cfg.TranscodeTaskTimeout)
	enqueuer.SetArchiveQueue(cfg.ArchiveExtractQueue)
	defer enqueuer.Close()
	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
	})
	defer redisClient.Close()
	if err := redisClient.Ping(context.Background()).Err(); err != nil {
		return fmt.Errorf("ping redis: %w", err)
	}

	uploadSvc := services.NewUploadService(repo, cfg.UploadTempDir, cfg.StorageRoot, logger)
	chunkUploadSvc := services.NewChunkUploadService(cfg.UploadTempDir)
	recSvc := services.NewRecommendService(repo)
	scrapeSvc := services.NewScraperService(repo, cfg.TMDBAPIKey, cfg.TMDBBaseURL, cfg.StorageRoot, cfg.PosterStoragePath, cfg.TMDBTimeout)
	configureAVScraper(scrapeSvc, cfg)
	configureContentTranslation(scrapeSvc, cfg)
	appSvc := services.NewAppService(repo)
	imageSvc := services.NewImageService(repo, cfg.UploadTempDir, cfg.StorageRoot, logger)
	subtitleSvc := services.NewSubtitleService(repo, cfg.StorageRoot, logger)
	archiveImportSvc := services.NewArchiveImportService(pool, uploadSvc, imageSvc, repo, archiveImportQueueAdapter{enqueuer: enqueuer}, cfg.StorageRoot, cfg.UploadTempDir, logger)
	hermesForumRepo := repository.NewHermesForumRepository(repo)
	hermesForumSvc := services.NewHermesForumService(hermesForumRepo)
	telegramTasks := queue.NewTelegramTaskEnqueuer(cfg.RedisAddr, cfg.RedisPassword, cfg.TelegramRealtimeQueue, cfg.TelegramBackfillQueue, cfg.TelegramControlQueue)
	defer telegramTasks.Close()
	telegramSourceSvc := services.NewTelegramSourceService(repo, telegramTasks)
	var telegramManagementSvc *services.TelegramManagementService
	if cfg.TelegramControlToken != "" {
		controlClient, err := telegram.NewControlClient(telegram.ControlClientConfig{
			BaseURL: cfg.TelegramControlURL,
			Token:   cfg.TelegramControlToken,
		})
		if err != nil {
			return fmt.Errorf("创建 Telegram 控制客户端: %w", err)
		}
		telegramConfirmations := services.NewTelegramConfirmationService(services.TelegramConfirmationServiceConfig{
			Repository: repo,
		})
		telegramManagementSvc = services.NewTelegramManagementService(services.TelegramManagementServiceConfig{
			Control:       controlClient,
			Sources:       telegramSourceSvc,
			Audits:        repo,
			Confirmations: telegramConfirmations,
		})
	}
	passwordVaultCipher, err := services.NewPasswordVaultCipher(cfg.PasswordVaultKey)
	if err != nil {
		return err
	}

	scrapeSvc.ConfigureAVSessionCipher(passwordVaultCipher)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(gin.Logger())
	api := handlers.NewAPI(
		repo,
		uploadSvc,
		chunkUploadSvc,
		recSvc,
		scrapeSvc,
		appSvc,
		imageSvc,
		subtitleSvc,
		archiveImportSvc,
		hermesForumSvc,
		telegramManagementSvc,
		enqueuer,
		logger,
		redisClient,
		cfg.RedisAddr,
		cfg.RedisPassword,
		cfg.AsynqQueue,
		cfg.JWTSecret,
		cfg.PlayURLSignSecret,
		cfg.HermesAPIToken,
		cfg.AccessTokenTTL,
		cfg.RefreshTokenTTL,
		cfg.MaxVideoSize,
		cfg.StorageRoot,
		cfg.UploadTempDir,
		cfg.ServerLogPath,
		cfg.AdminWebDistPath,
		cfg.EnableSwagger,
		handlers.ImageGenerationConfig{
			APIURL:  cfg.ImageGenerationAPIURL,
			APIKey:  cfg.ImageGenerationAPIKey,
			Model:   cfg.ImageGenerationModel,
			Timeout: cfg.ImageGenerationTimeout,
		},
		passwordVaultCipher,
	)
	api.SetTranscodeService(transSvc)
	var telegramForumDownload *forumdownload.Service
	if cfg.CloudDownloadEnabled {
		cloudClient := cloud.NewClient(cfg.CloudBrowserCDP, cfg.CloudBrowserApp)
		cloudClient.Guard = repo.CloudGuard()
		cloudRepo := repository.NewCloudDownloadRepository(pool)
		cloudImportRepo := repository.NewCloudDownloadImportRepository(pool)
		cloudSvc := services.NewCloudDownloadService(cloudRepo, cloudClient, cfg.DownloadDir, enqueuer, logger)
		cloudSvc.SetImportSummaryRepository(cloudImportRepo)
		cloudSvc.SetDramaImportSummaryRepository(repo)
		cloudImportSvc := services.NewCloudDownloadImportService(
			cloudRepo,
			cloudImportRepo,
			repo,
			uploadSvc,
			archiveImportSvc,
			archiveImportQueueAdapter{enqueuer: enqueuer},
			cfg.DownloadDir,
			cfg.StorageRoot,
			logger,
		)
		cloudBatchRepo := repository.NewCloudIngestBatchRepository(pool)
		cloudSvc.SetIngestBatchRepository(cloudBatchRepo)
		cloudSvc.SetBatchAutoImporter(cloudImportSvc)
		cloudImportSvc.SetIngestBatchRepository(cloudBatchRepo)
		api.SetCloudIngestBatchRepository(cloudBatchRepo)
		cloudFileDeletionRepo := repository.NewCloudDownloadFileDeletionRepository(pool)
		cloudSvc.SetFileDeletionSummaryRepository(cloudFileDeletionRepo)
		cloudFileDeletionSvc := services.NewCloudFileDeletionService(cloudRepo, cloudImportRepo, cloudFileDeletionRepo, cloudClient, cfg.DownloadDir, logger)
		cloudLocalFileSvc := services.NewCloudLocalFileDeletionService(cloudRepo, cloudImportRepo, cfg.DownloadDir, logger)
		telegramForumDownload = forumdownload.New(pool, cloudSvc, logger)
		api.SetCloudDownloadService(cloudSvc)
		drive := cloud.NewDrive(cloudClient)
		scrapeSvc.SetAVDrive(drive)
		api.SetDrive(drive, cloudRepo)
		seriesCtx, stopSeries := context.WithCancel(context.Background())
		defer stopSeries()
		go api.RunSubtitleScans(seriesCtx, logger)
		go api.RunTVScans(seriesCtx, logger)
		go api.RunTVImports(seriesCtx, logger)
		api.SetDramaImportService(services.NewDramaImportService(
			repo, uploadSvc, archiveImportSvc, cloudRepo,
			dramaImportQueueAdapter{enqueuer: enqueuer}, cfg.StorageRoot, logger,
		))
		api.SetCloudDownloadImportService(cloudImportSvc)
		api.SetCloudFileDeletionService(cloudFileDeletionSvc)
		api.SetCloudLocalFileDeletionService(cloudLocalFileSvc)
		logger.Info("cloud download enabled", "cdp", cfg.CloudBrowserCDP, "download_dir", cfg.DownloadDir)
	}
	if subtitles, err := services.NewAVSubtitleQueue(repo, cfg.StorageRoot, cfg.UploadTempDir, cfg.AVSubtitleTokenFile, logger); err == nil {
		subCtx, stopSubtitles := context.WithCancel(context.Background())
		defer stopSubtitles()
		api.EnableAVSubtitles()
		logger.Info("AV 中文字幕队列已启用", "pipeline", "A")
		go subtitles.Run(subCtx)
	} else {
		logger.Info("未启用 AV 中文字幕任务", "reason", err)
	}
	forumdownload.Register(r, telegramForumDownload, cfg.TelegramForumDownloadToken, cfg.TelegramForumOwnerID)
	api.Register(r)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("http server started", "addr", cfg.HTTPAddr)
		errCh <- srv.ListenAndServe()
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		logger.Info("shutdown signal received", "signal", sig.String())
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			return fmt.Errorf("http shutdown: %w", err)
		}
		return nil
	case err := <-errCh:
		if err == nil || err == http.ErrServerClosed {
			return nil
		}
		return fmt.Errorf("http serve: %w", err)
	}
}

func runWorker(cfg config.Config, repo *repository.VideoRepository, transSvc *services.TranscodeService, logger *slog.Logger) error {
	mux := asynq.NewServeMux()
	enqueuer := queue.NewEnqueuer(cfg.RedisAddr, cfg.RedisPassword, cfg.AsynqQueue, cfg.CloudDownloadQueue, cfg.CloudIngestQueue, cfg.TranscodeTaskTimeout)
	enqueuer.SetArchiveQueue(cfg.ArchiveExtractQueue)
	defer enqueuer.Close()
	scrapeSvc := services.NewScraperService(repo, cfg.TMDBAPIKey, cfg.TMDBBaseURL, cfg.StorageRoot, cfg.PosterStoragePath, cfg.TMDBTimeout)
	configureAVScraper(scrapeSvc, cfg)
	configureContentTranslation(scrapeSvc, cfg)
	subtitleSvc := services.NewSubtitleService(repo, cfg.StorageRoot, logger)
	sessionCipher, err := services.NewPasswordVaultCipher(cfg.PasswordVaultKey)
	if err != nil {
		return err
	}
	scrapeSvc.ConfigureAVSessionCipher(sessionCipher)
	processor := queue.NewProcessor(repo, transSvc, scrapeSvc, subtitleSvc, enqueuer, logger, cfg.StorageRoot)
	processor.UploadTempDir = cfg.UploadTempDir
	archivePoolConfig, err := pgxpool.ParseConfig(cfg.PostgresDSN)
	if err != nil {
		return fmt.Errorf("parse archive pool config: %w", err)
	}
	archivePoolConfig.MaxConns = int32(2*(cfg.MaxTranscodeWorkers+cfg.ArchiveExtractWorkers) + 8)
	pool, err := pgxpool.NewWithConfig(context.Background(), archivePoolConfig)
	if err != nil {
		return fmt.Errorf("create archive extract pool: %w", err)
	}
	defer pool.Close()
	uploadSvc := services.NewUploadService(repo, cfg.UploadTempDir, cfg.StorageRoot, logger)
	imageSvc := services.NewImageService(repo, cfg.UploadTempDir, cfg.StorageRoot, logger)
	archiveImportSvc := services.NewArchiveImportService(pool, uploadSvc, imageSvc, repo, archiveImportQueueAdapter{enqueuer: enqueuer}, cfg.StorageRoot, cfg.UploadTempDir, logger)
	processor.SetArchiveExtractService(archiveImportSvc)
	dramaImportSvc := services.NewDramaImportService(
		repo, uploadSvc, archiveImportSvc, nil,
		dramaImportQueueAdapter{enqueuer: enqueuer}, cfg.StorageRoot, logger,
	)
	processor.SetDramaImportService(dramaImportSvc)
	workspaceCtx, workspaceCancel := context.WithCancel(context.Background())
	defer workspaceCancel()
	go archiveImportSvc.RunWorkspaceReconciler(workspaceCtx)

	for _, kind := range []string{"match", "poster", "backdrop", "actors"} {
		go scrapeSvc.RunMovieJobs(workspaceCtx, repo, logger, kind)
	}
	go processor.RunRotationReconciler(workspaceCtx)
	go processor.RunRotationBatchPreviews(workspaceCtx)
	go processor.RunRotationBatches(workspaceCtx)
	go services.RunLTXSync(workspaceCtx, repo, logger, sessionCipher)
	go services.RunLTXMatching(workspaceCtx, repo, logger)
	if cfg.CloudDownloadEnabled {
		cloudClient := cloud.NewClient(cfg.CloudBrowserCDP, cfg.CloudBrowserApp)
		cloudClient.Guard = repo.CloudGuard()
		cloudRepo := repository.NewCloudDownloadRepository(pool)
		cloudImportRepo := repository.NewCloudDownloadImportRepository(pool)
		cloudSvc := services.NewCloudDownloadService(cloudRepo, cloudClient, cfg.DownloadDir, enqueuer, logger)
		cloudSvc.SetImportSummaryRepository(cloudImportRepo)
		cloudSvc.SetDramaImportSummaryRepository(repo)
		dramaImportSvc.SetTaskStore(cloudRepo)
		cloudImportSvc := services.NewCloudDownloadImportService(
			cloudRepo,
			cloudImportRepo,
			repo,
			uploadSvc,
			archiveImportSvc,
			archiveImportQueueAdapter{enqueuer: enqueuer},
			cfg.DownloadDir,
			cfg.StorageRoot,
			logger,
		)
		cloudBatchRepo := repository.NewCloudIngestBatchRepository(pool)
		cloudSvc.SetIngestBatchRepository(cloudBatchRepo)
		cloudSvc.SetBatchAutoImporter(cloudImportSvc)
		cloudImportSvc.SetIngestBatchRepository(cloudBatchRepo)
		stopBrowserWatch := cloudSvc.StartBrowserFileWatch(workspaceCtx)
		defer stopBrowserWatch()
		processor.SetCloudDownloadService(cloudSvc)
		drive := cloud.NewDrive(cloudClient)
		scrapeSvc.SetAVDrive(drive)
		go cloudClient.Guard.RunNotifications(workspaceCtx, sessionCipher)
		go services.RunMagnetScans(workspaceCtx, repo, cloudRepo, drive, logger)
		go services.RunTVSkip(workspaceCtx, repo, drive, cfg.DownloadDir, logger)
		go cloudSvc.RunLTXDownloads(workspaceCtx, repo, drive, logger)
		go services.RunCloudLocalizer(workspaceCtx, repo, drive, cfg.StorageRoot, logger)
		processor.SetCloudDownloadImportService(cloudImportSvc)
		// Recover rows left behind by a hard deploy kill or a lost enqueue.
		// asynq task IDs make repeated reconciliation safe across workers.
		reconcileCtx, reconcileCancel := context.WithCancel(context.Background())
		defer reconcileCancel()
		go cloudSvc.RunReconciler(reconcileCtx, 2*time.Minute)
		logger.Info("cloud download worker enabled", "cdp", cfg.CloudBrowserCDP, "download_dir", cfg.DownloadDir)
	}
	go scrapeSvc.RunAVJobs(workspaceCtx, repo, logger)
	go scrapeSvc.RunLTXTranslations(workspaceCtx, repo, logger)
	processor.Register(mux)

	redisOpt := asynq.RedisClientOpt{Addr: cfg.RedisAddr, Password: cfg.RedisPassword}
	workerQueues := map[string]int{
		cfg.AsynqQueue: 10,
	}
	queueNames := []string{cfg.AsynqQueue}
	if cfg.CloudDownloadEnabled {
		// 导入走高权重队列，紧跟转码/解包；下载单独起一个 server，
		// 因为 asynq 的并发槽位是全局的：同 server 里一条最长 6 小时的下载
		// 会把导入饿死，权重只在槽位释放时才起作用。
		workerQueues[cfg.CloudIngestQueue] = 30
		queueNames = append(queueNames, cfg.CloudIngestQueue)
	}

	srv := asynq.NewServer(
		redisOpt,
		asynq.Config{
			Concurrency: cfg.MaxTranscodeWorkers,
			Queues:      workerQueues,
		},
	)
	logger.Info("worker started", "concurrency", cfg.MaxTranscodeWorkers, "queues", queueNames)
	// 归档队列独立限流，避免多个批次同时争用机械盘。
	archiveSrv := asynq.NewServer(redisOpt, asynq.Config{Concurrency: max(1, cfg.ArchiveExtractWorkers), Queues: map[string]int{cfg.ArchiveExtractQueue: 1}})
	if err := archiveSrv.Start(mux); err != nil {
		return fmt.Errorf("start archive server: %w", err)
	}
	defer archiveSrv.Shutdown()
	logger.Info("archive worker started", "queue", cfg.ArchiveExtractQueue, "concurrency", max(1, cfg.ArchiveExtractWorkers))

	var downloadSrv *asynq.Server
	if cfg.CloudDownloadEnabled {
		downloadConcurrency := cfg.CloudDownloadConcurrency
		if downloadConcurrency < 1 {
			downloadConcurrency = 1
		}
		downloadSrv = asynq.NewServer(
			redisOpt,
			asynq.Config{
				Concurrency: downloadConcurrency,
				Queues:      map[string]int{cfg.CloudDownloadQueue: 1},
			},
		)
		logger.Info("cloud download server started", "concurrency", downloadConcurrency, "queue", cfg.CloudDownloadQueue)
		if err := downloadSrv.Start(mux); err != nil {
			return fmt.Errorf("start cloud download server: %w", err)
		}
		defer downloadSrv.Shutdown()
	}

	if err := srv.Run(mux); err != nil {
		return fmt.Errorf("run asynq server: %w", err)
	}
	return nil
}
