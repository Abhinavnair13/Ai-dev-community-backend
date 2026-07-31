package logger

import (
	"fmt"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// New creates a production-ready Zap logger.
// In development mode (dev=true), it uses a human-readable console encoder.
func New(dev bool) (*zap.SugaredLogger, error) {
	var cfg zap.Config

	if dev {
		cfg = zap.NewDevelopmentConfig()
		cfg.EncoderConfig.EncodeLevel = zapcore.CapitalColorLevelEncoder
	} else {
		cfg = zap.NewProductionConfig()
	}

	logger, err := cfg.Build(zap.AddCallerSkip(0))
	if err != nil {
		return nil, fmt.Errorf("logger: build: %w", err)
	}

	return logger.Sugar(), nil
}

// Sync flushes any buffered log entries. Call defer logger.Sync() in main.
func Sync(l *zap.SugaredLogger) {
	_ = l.Sync()
}
