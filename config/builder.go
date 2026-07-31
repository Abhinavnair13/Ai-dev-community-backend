package config

import (
	"developer-community/backend/common/logger"
	"developer-community/backend/internal/services"

	"go.uber.org/zap"
)

type AppBuilder struct {
	cfg    *Config
	appCtx *AppContext
	log    *zap.SugaredLogger
}

func NewAppBuilder() *AppBuilder {
	l, err := logger.New(true)
	if err != nil {
		panic("failed to initialize logger: " + err.Error())
	}
	return &AppBuilder{log: l}
}

func (b *AppBuilder) WithAppConfig() *AppBuilder {
	cfg, err := Load("")
	if err != nil {
		b.log.Fatal("failed to load config", zap.Error(err))
	}
	b.cfg = cfg
	return b
}

func (b *AppBuilder) WithAppContext() *AppBuilder {
	db, err := ConnectDB(&b.cfg.Database)
	if err != nil {
		b.log.Fatal("failed to connect to database", zap.Error(err))
	}

	rdb, err := ConnectRedis(&b.cfg.Redis)
	if err != nil {
		b.log.Fatal("failed to connect to Redis", zap.Error(err))
	}

	aiClient := buildAIClient(b.cfg, b.log)

	b.appCtx = &AppContext{
		Logger:   b.log,
		DB:       db,
		Redis:    rdb,
		Config:   b.cfg,
		AIClient: aiClient,
	}

	return b
}

func (b *AppBuilder) Build() ApplicationContext {
	return b.appCtx
}

func buildAIClient(cfg *Config, log *zap.SugaredLogger) services.AIClient {
	switch cfg.AI.Provider {
	case "openai":
		log.Info("AI provider: OpenAI (stub — implement OpenAIClient.Embed)")
		return services.NewOpenAIClient(cfg.AI.OpenAIAPIKey, cfg.AI.OpenAIModel, log)
	default:
		model := cfg.AI.GeminiModel
		if model == "" {
			model = "gemini-embedding-001"
		}
		log.Infof("AI provider: Gemini, model: %s", model)
		return services.NewGeminiClient(cfg.AI.GeminiAPIKey, model, log)
	}
}
