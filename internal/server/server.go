package server

import (
	"context"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"developer-community/backend/config"
	"developer-community/backend/internal/api/controllers"
	"developer-community/backend/internal/realtime"
	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/routes"
	"developer-community/backend/internal/services"
	"developer-community/backend/internal/worker"
	"developer-community/backend/middlewares"

	"github.com/gin-gonic/gin"
)

// Server wraps the HTTP server and its dependencies.
type Server struct {
	appCtx config.ApplicationContext
	router *gin.Engine
	http   *http.Server
}

// NewServer creates a new Server with a Gin engine, global middleware, and all
// dependencies wired from appCtx.
func NewServer(appCtx config.ApplicationContext) *Server {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(middlewares.RequestLogger(appCtx.GetLogger()))
	router.Use(middlewares.CORSMiddleware())

	return &Server{appCtx: appCtx, router: router}
}

// AddRoutes wires all controllers and returns the Server for chaining.
func (s *Server) AddRoutes() *Server {
	appCtx := s.appCtx
	db := appCtx.GetDB()
	rdb := appCtx.GetRedis()
	cfg := appCtx.GetConfig()
	ai := appCtx.GetAIClient()
	logger := appCtx.GetLogger()

	// Repositories
	postRepo := repo.NewPostRepo(db, logger)
	communityRepo := repo.NewCommunityRepo(db, logger)
	jobRepo := repo.NewJobRepo(db, logger)
	notifRepo := repo.NewNotificationRepo(db, logger)
	userRepo := repo.NewUserRepo(db, logger)

	// Realtime
	pubsub := realtime.NewPubSub(rdb)

	// Services
	authSvc := services.NewAuthService(userRepo, cfg.Auth.JWTSecret, cfg.Auth.JWTExpiryHours, logger)
	communitySvc := services.NewCommunityService(communityRepo, postRepo, rdb, ai, cfg.Feed.CacheTTLSeconds, cfg.Feed.DefaultPageSize, logger)
	postSvc := services.NewPostService(postRepo, communityRepo, jobRepo, db, logger)
	searchSvc := services.NewSearchService(postRepo, ai, logger)
	notifSvc := services.NewNotificationService(notifRepo, pubsub, logger)

	// Controllers
	authCtrl := controllers.NewAuthController(authSvc, logger)
	communityCtrl := controllers.NewCommunityController(communitySvc, logger)
	feedCtrl := controllers.NewFeedController(communitySvc, logger)
	postCtrl := controllers.NewPostController(postSvc, logger)
	searchCtrl := controllers.NewSearchController(searchSvc, logger)
	relatedCtrl := controllers.NewRelatedController(searchSvc, logger)
	notifCtrl := controllers.NewNotificationController(notifSvc, logger)
	streamCtrl := controllers.NewStreamController(pubsub, logger, authSvc)

	routes.RegisterRoutes(s.router, cfg, authSvc, authCtrl, communityCtrl, feedCtrl, postCtrl, searchCtrl, relatedCtrl, notifCtrl, streamCtrl)

	return s
}

// Start begins listening and serving HTTP requests asynchronously.
func (s *Server) Start() *http.Server {
	addr := s.appCtx.GetConfig().Server.Addr()
	ctx, cancel := context.WithCancel(context.Background())
	s.http = &http.Server{
		Addr:         addr,
		Handler:      s.router,
		ReadTimeout:  s.appCtx.GetConfig().Server.ReadTimeout,
		WriteTimeout: s.appCtx.GetConfig().Server.WriteTimeout,
		BaseContext: func(l net.Listener) context.Context {
			return ctx
		},
	}
	s.http.RegisterOnShutdown(cancel)

	s.appCtx.GetLogger().Infow("API server starting", "addr", addr)

	go func() {
		if err := s.http.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			s.appCtx.GetLogger().Fatalw("http server failed to start", "error", err)
		}
	}()

	return s.http
}

// StartWorker begins the background classification worker process asynchronously.
func (s *Server) StartWorker() {
	appCtx := s.appCtx
	db := appCtx.GetDB()
	rdb := appCtx.GetRedis()
	cfg := appCtx.GetConfig()
	ai := appCtx.GetAIClient()
	logger := appCtx.GetLogger()

	postRepo := repo.NewPostRepo(db, logger)
	communityRepo := repo.NewCommunityRepo(db, logger)
	jobRepo := repo.NewJobRepo(db, logger)
	notifRepo := repo.NewNotificationRepo(db, logger)

	pubsub := realtime.NewPubSub(rdb)

	classifier := worker.NewClassifier(
		postRepo,
		communityRepo,
		jobRepo,
		notifRepo,
		ai,
		pubsub,
		logger,
		worker.ClassifierConfig{
			Threshold:     cfg.Worker.SimilarityThreshold,
			MaxAttempts:   cfg.Worker.MaxAttempts,
			BatchSize:     cfg.Worker.BatchSize,
			PollInterval:  time.Duration(cfg.Worker.PollIntervalSeconds) * time.Second,
			ClassifyDelay: time.Duration(cfg.Worker.ClassificationDelaySecs) * time.Second,
		},
	)

	ctx, _ := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)

	go func() {
		logger.Info("starting classification worker")
		classifier.Run(ctx)
		logger.Info("worker exited cleanly")
	}()
}
