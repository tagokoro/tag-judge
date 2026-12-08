package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tagokoro/tag-judge/backend/internal/config"
	"github.com/tagokoro/tag-judge/backend/internal/handler"
	judgeinfra "github.com/tagokoro/tag-judge/backend/internal/infra/judge"
	"github.com/tagokoro/tag-judge/backend/internal/infra/oauth"
	"github.com/tagokoro/tag-judge/backend/internal/infra/postgres"
	"github.com/tagokoro/tag-judge/backend/internal/mcpserver"
	appmiddleware "github.com/tagokoro/tag-judge/backend/internal/middleware"
	"github.com/tagokoro/tag-judge/backend/internal/repository"
	"github.com/tagokoro/tag-judge/backend/internal/router"
	"github.com/tagokoro/tag-judge/backend/internal/usecase"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()

	problemRepo := postgres.NewProblemRepository(db)
	testCaseRepo := postgres.NewTestCaseRepository(db)
	codeRunRepo := postgres.NewCodeRunRepository(db)
	submissionRepo := postgres.NewSubmissionRepository(db)
	authRepo := postgres.NewAuthRepository(db)
	oauthRepo := postgres.NewOAuthRepository(db)
	groupRepo := postgres.NewGroupRepository(db)
	userProfileRepo := postgres.NewUserProfileRepository(db)
	categoryRepo := postgres.NewCategoryRepository(db)
	libraryRepo := postgres.NewLibraryRepository(db)
	libraryVersionRepo := postgres.NewLibraryVersionRepository(db)
	sourceCodeStorage, executionDispatcher, err := buildJudgeInfra(ctx, cfg)
	if err != nil {
		return err
	}
	avatarStorage, err := buildAvatarStorage(ctx, cfg)
	if err != nil {
		return err
	}
	googleProvider := oauth.NewGoogleProvider(
		cfg.GoogleOAuthClientID,
		cfg.GoogleOAuthSecret,
		cfg.GoogleOAuthRedirectURL,
	)

	admissionControl := postgres.NewAdmissionControl(db, postgres.AdmissionLimits{
		UserRateLimit:          cfg.AdmissionUserRateLimit,
		UserRateWindow:         time.Duration(cfg.AdmissionUserRateWindowSeconds) * time.Second,
		UserOutstandingLimit:   cfg.AdmissionUserOutstandingLimit,
		GlobalOutstandingLimit: cfg.AdmissionGlobalOutstandingLimit,
		LockTimeout:            time.Duration(cfg.AdmissionLockTimeoutMS) * time.Millisecond,
	})
	if err := admissionControl.Validate(); err != nil {
		return err
	}

	problemUsecase := usecase.NewProblemUsecase(problemRepo, testCaseRepo)
	testCaseUsecase := usecase.NewTestCaseUsecase(problemRepo, testCaseRepo, sourceCodeStorage)
	codeRunUsecase := usecase.NewCodeRunUsecase(codeRunRepo, sourceCodeStorage, admissionControl, cfg.CodeRunTimeLimitMS, cfg.IdempotencyKeyMaxLength)
	submissionUsecase := usecase.NewSubmissionUsecase(submissionRepo, problemRepo, sourceCodeStorage, admissionControl, cfg.IdempotencyKeyMaxLength)
	submissionPublisher := postgres.NewSubmissionOutboxPublisher(db, executionDispatcher, slog.Default())
	codeRunPublisher := postgres.NewCodeRunOutboxPublisher(db, executionDispatcher, slog.Default())
	go submissionPublisher.Run(ctx, time.Second)
	go codeRunPublisher.Run(ctx, time.Second)
	authUsecase := usecase.NewAuthUsecase(authRepo, googleProvider, cfg.SessionTTL)
	oauthUsecase := usecase.NewOAuthUsecase(oauthRepo, cfg.PublicBaseURL+"/mcp")
	groupUsecase := usecase.NewGroupUsecase(groupRepo)
	userProfileUsecase := usecase.NewUserProfileUsecase(userProfileRepo, avatarStorage)
	categoryUsecase := usecase.NewCategoryUsecase(categoryRepo, userProfileRepo)
	userContentUsecase := usecase.NewUserContentUsecase(userProfileRepo, categoryRepo, libraryRepo, problemRepo, postgres.NewActivityRepository(db))
	libraryUsecase := usecase.NewLibraryUsecase(categoryRepo, libraryRepo)
	libraryVersionUsecase := usecase.NewLibraryVersionUsecase(libraryUsecase, libraryVersionRepo)

	problemHandler := handler.NewProblemHandler(problemUsecase)
	testCaseHandler := handler.NewTestCaseHandler(testCaseUsecase)
	codeRunHandler := handler.NewCodeRunHandler(codeRunUsecase)
	submissionHandler := handler.NewSubmissionHandler(submissionUsecase)
	groupHandler := handler.NewGroupHandler(groupUsecase)
	meHandler := handler.NewMeHandler(userProfileUsecase)
	authHandler := handler.NewAuthHandler(authUsecase, cfg.CookieSecure, cfg.AuthSuccessRedirectURL)
	authMiddleware := appmiddleware.NewAuthMiddleware(authRepo, oauthRepo, cfg.DevHeaderAuth).
		WithResourceMetadata(handler.ResourceMetadataURL(cfg.PublicBaseURL))
	userProfileHandler := handler.NewUserProfileHandler(userProfileUsecase, userContentUsecase)
	categoryHandler := handler.NewCategoryHandler(categoryUsecase)
	libraryHandler := handler.NewLibraryHandler(libraryUsecase)
	libraryVersionHandler := handler.NewLibraryVersionHandler(libraryVersionUsecase)
	oauthHandler := handler.NewOAuthHandler(oauthUsecase, cfg.PublicBaseURL, cfg.CookieSecure)
	mcpHandler := mcpserver.NewHandler(mcpserver.Deps{
		Problems:     problemUsecase,
		TestCases:    testCaseUsecase,
		Submissions:  submissionUsecase,
		SubmitWait:   cfg.MCPSubmitWait,
		PollInterval: 500 * time.Millisecond,
	})

	server := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: router.New(router.Handlers{
			Problems:        problemHandler,
			TestCases:       testCaseHandler,
			CodeRuns:        codeRunHandler,
			Groups:          groupHandler,
			Submissions:     submissionHandler,
			Me:              meHandler,
			AuthHTTP:        authHandler,
			Auth:            authMiddleware,
			Profiles:        userProfileHandler,
			Categories:      categoryHandler,
			Libraries:       libraryHandler,
			LibraryVersions: libraryVersionHandler,
			OAuth:           oauthHandler,
			MCP:             mcpHandler,
		}),
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("api server listening", "addr", server.Addr)
		errCh <- server.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	case err := <-errCh:
		if err == http.ErrServerClosed {
			return nil
		}
		return err
	}
}

func buildJudgeInfra(ctx context.Context, cfg config.Config) (repository.ArtifactStorage, repository.ExecutionDispatcher, error) {
	if !cfg.AWSJudgeInfraEnabled() {
		if cfg.JudgeStorageBucket != "" || cfg.JudgeSubmissionsQueue != "" {
			slog.Warn(
				"AWS judge infra is partially configured; using local judge adapters",
				"bucket_configured", cfg.JudgeStorageBucket != "",
				"queue_configured", cfg.JudgeSubmissionsQueue != "",
			)
		}
		return judgeinfra.NewFileSourceCodeStorage(cfg.SourceCodeRoot),
			judgeinfra.NewLoggingDispatcher(slog.Default()),
			nil
	}

	awsConfig, err := judgeinfra.LoadAWSConfig(ctx, cfg.AWSRegion, cfg.AWSEndpointURL)
	if err != nil {
		return nil, nil, err
	}
	dispatcher, err := judgeinfra.NewSQSDispatcher(ctx, awsConfig, cfg.JudgeSubmissionsQueue, cfg.AWSEndpointURL)
	if err != nil {
		return nil, nil, err
	}
	var executionDispatcher repository.ExecutionDispatcher = dispatcher
	if cfg.JudgeWorkerInstanceName != "" {
		waker, err := judgeinfra.NewWorkerWaker(awsConfig, dispatcher.QueueURL(), cfg.JudgeWorkerInstanceName, slog.Default())
		if err != nil {
			return nil, nil, err
		}
		go waker.Run(ctx, 15*time.Second)
		executionDispatcher = judgeinfra.NewWakingDispatcher(dispatcher, waker, slog.Default())
	}
	slog.Info(
		"using AWS judge infra adapters",
		"region", cfg.AWSRegion,
		"endpoint_configured", cfg.AWSEndpointURL != "",
		"bucket", cfg.JudgeStorageBucket,
		"queue", cfg.JudgeSubmissionsQueue,
		"worker_instance_name", cfg.JudgeWorkerInstanceName,
	)
	return judgeinfra.NewS3SourceCodeStorage(awsConfig, cfg.JudgeStorageBucket, cfg.AWSEndpointURL), executionDispatcher, nil
}

// buildAvatarStorage keeps avatars in the judge artifact bucket when the AWS
// judge infra is on, and on local disk otherwise, like the source code.
func buildAvatarStorage(ctx context.Context, cfg config.Config) (repository.AvatarStorage, error) {
	if !cfg.AWSJudgeInfraEnabled() {
		return judgeinfra.NewFileAvatarStorage(cfg.SourceCodeRoot), nil
	}
	awsConfig, err := judgeinfra.LoadAWSConfig(ctx, cfg.AWSRegion, cfg.AWSEndpointURL)
	if err != nil {
		return nil, err
	}
	return judgeinfra.NewS3AvatarStorage(awsConfig, cfg.JudgeStorageBucket, cfg.AWSEndpointURL), nil
}
