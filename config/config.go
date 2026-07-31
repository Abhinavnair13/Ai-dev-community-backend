package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/spf13/viper"
)

// Config holds all application configuration loaded from config.toml.
type Config struct {
	Server   ServerConfig
	Database DatabaseConfig
	Redis    RedisConfig
	Auth     AuthConfig
	AI       AIConfig
	Worker   WorkerConfig
	Feed     FeedConfig
	Routes   RoutesConfig
}

type ServerConfig struct {
	Host                string        `mapstructure:"host"`
	Port                int           `mapstructure:"port"`
	ReadTimeoutSeconds  int           `mapstructure:"read_timeout_seconds"`
	WriteTimeoutSeconds int           `mapstructure:"write_timeout_seconds"`
	ReadTimeout         time.Duration `mapstructure:"-"`
	WriteTimeout        time.Duration `mapstructure:"-"`
}

type DatabaseConfig struct {
	DSN             string `mapstructure:"dsn"`
	MaxOpenConns    int    `mapstructure:"max_open_conns"`
	MaxIdleConns    int    `mapstructure:"max_idle_conns"`
	ConnMaxLifetime string `mapstructure:"conn_max_lifetime"`
}

type RedisConfig struct {
	Addr     string `mapstructure:"addr"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

type AuthConfig struct {
	JWTSecret      string `mapstructure:"jwt_secret"`
	JWTExpiryHours int    `mapstructure:"jwt_expiry_hours"`
}

type AIConfig struct {
	Provider     string `mapstructure:"provider"`
	GeminiAPIKey string `mapstructure:"gemini_api_key"`
	GeminiModel  string `mapstructure:"gemini_model"`
	OpenAIAPIKey string `mapstructure:"openai_api_key"`
	OpenAIModel  string `mapstructure:"openai_model"`
}

type WorkerConfig struct {
	PollIntervalSeconds     int     `mapstructure:"poll_interval_seconds"`
	ClassificationDelaySecs int     `mapstructure:"classification_delay_secs"`
	SimilarityThreshold     float64 `mapstructure:"similarity_threshold"`
	MaxAttempts             int     `mapstructure:"max_attempts"`
	BatchSize               int     `mapstructure:"batch_size"`
}

type FeedConfig struct {
	DefaultPageSize int `mapstructure:"default_page_size"`
	CacheTTLSeconds int `mapstructure:"cache_ttl_seconds"`
}

type RoutesConfig struct {
	Health           string `mapstructure:"health"`
	AuthGroup        string `mapstructure:"auth_group"`
	Register         string `mapstructure:"register"`
	Login            string `mapstructure:"login"`
	ApiGroup         string `mapstructure:"api_group"`
	Communities      string `mapstructure:"communities"`
	JoinCommunity    string `mapstructure:"join_community"`
	LeaveCommunity   string `mapstructure:"leave_community"`
	CommunityFeed    string `mapstructure:"community_feed"`
	Posts            string `mapstructure:"posts"`
	PostDetail       string `mapstructure:"post_detail"`
	MyPosts          string `mapstructure:"my_posts"`
	SearchPosts      string `mapstructure:"search_posts"`
	RelatedPosts     string `mapstructure:"related_posts"`
	Notifications    string `mapstructure:"notifications"`
	ReadNotification string `mapstructure:"read_notification"`
	Stream           string `mapstructure:"stream"`
}

// Load reads configuration from config.toml using Viper.
func Load(cfgPath string) (*Config, error) {
	v := viper.New()

	if cfgPath != "" {
		v.SetConfigFile(cfgPath)
	} else {
		v.SetConfigName("config")
		v.SetConfigType("toml")
		v.AddConfigPath(".")
		v.AddConfigPath("./backend")
	}

	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("config: reading config file: %w", err)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("config: unmarshalling config: %w", err)
	}

	// Derive durations from raw int fields
	cfg.Server.ReadTimeout = time.Duration(cfg.Server.ReadTimeoutSeconds) * time.Second
	cfg.Server.WriteTimeout = time.Duration(cfg.Server.WriteTimeoutSeconds) * time.Second

	return &cfg, nil
}

// Addr returns the formatted listen address for the HTTP server.
func (s *ServerConfig) Addr() string {
	return fmt.Sprintf("%s:%d", s.Host, s.Port)
}
