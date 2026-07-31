package config

import (
	"developer-community/backend/internal/services"

	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

// ApplicationContext is the dependency injection interface shared by the API
// server and the worker process. Both processes build their own concrete
// AppContext from the same config package.
type ApplicationContext interface {
	GetLogger() *zap.SugaredLogger
	GetDB() *sqlx.DB
	GetRedis() *redis.Client
	GetConfig() *Config
	GetAIClient() services.AIClient
}

// AppContext is the concrete implementation of ApplicationContext.
type AppContext struct {
	Logger   *zap.SugaredLogger
	DB       *sqlx.DB
	Redis    *redis.Client
	Config   *Config
	AIClient services.AIClient
}

func (a *AppContext) GetLogger() *zap.SugaredLogger  { return a.Logger }
func (a *AppContext) GetDB() *sqlx.DB                { return a.DB }
func (a *AppContext) GetRedis() *redis.Client        { return a.Redis }
func (a *AppContext) GetConfig() *Config             { return a.Config }
func (a *AppContext) GetAIClient() services.AIClient { return a.AIClient }
