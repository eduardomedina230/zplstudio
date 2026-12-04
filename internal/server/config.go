package server

import (
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// Config is the process configuration. Zero values are replaced with defaults.
type Config struct {
	Port         int
	MaxBodyBytes int64
	Timeout      time.Duration
	MaxLabels    int
	// MaxPixels caps the summed label area of one render request.
	MaxPixels int
	// MaxConcurrency caps renders running at once; others wait for a slot
	// until their request times out.
	MaxConcurrency int
	CORSOrigins    []string
	LogLevel       slog.Level
}

const (
	defaultPort         = 8080
	defaultMaxBodyBytes = 5 << 20
	defaultTimeout      = 10 * time.Second
	defaultMaxLabels    = 50
	defaultMaxPixels    = 100_000_000
)

func defaultMaxConcurrency() int { return runtime.GOMAXPROCS(0) }

// ConfigFromEnv reads ZPLSTUDIO_* variables.
func ConfigFromEnv() (Config, error) {
	cfg := Config{
		Port:           defaultPort,
		MaxBodyBytes:   defaultMaxBodyBytes,
		Timeout:        defaultTimeout,
		MaxLabels:      defaultMaxLabels,
		MaxPixels:      defaultMaxPixels,
		MaxConcurrency: defaultMaxConcurrency(),
		LogLevel:       slog.LevelInfo,
	}
	if v := os.Getenv("ZPLSTUDIO_PORT"); v != "" {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 1 || n > 65535 {
			return Config{}, fmt.Errorf("ZPLSTUDIO_PORT must be a TCP port")
		}
		cfg.Port = n
	}
	if v := os.Getenv("ZPLSTUDIO_MAX_BODY_BYTES"); v != "" {
		n, err := parseBytes(v)
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("ZPLSTUDIO_MAX_BODY_BYTES must be a positive byte count")
		}
		cfg.MaxBodyBytes = n
	}
	if v := os.Getenv("ZPLSTUDIO_TIMEOUT"); v != "" {
		d, err := time.ParseDuration(strings.TrimSpace(v))
		if err != nil || d <= 0 {
			return Config{}, fmt.Errorf("ZPLSTUDIO_TIMEOUT must be a positive duration such as 10s")
		}
		cfg.Timeout = d
	}
	if v := os.Getenv("ZPLSTUDIO_MAX_LABELS"); v != "" {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("ZPLSTUDIO_MAX_LABELS must be a positive integer")
		}
		cfg.MaxLabels = n
	}
	if v := os.Getenv("ZPLSTUDIO_MAX_PIXELS"); v != "" {
		n, err := strconv.Atoi(strings.ReplaceAll(strings.TrimSpace(v), "_", ""))
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("ZPLSTUDIO_MAX_PIXELS must be a positive integer")
		}
		cfg.MaxPixels = n
	}
	if v := os.Getenv("ZPLSTUDIO_MAX_CONCURRENCY"); v != "" {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("ZPLSTUDIO_MAX_CONCURRENCY must be a positive integer")
		}
		cfg.MaxConcurrency = n
	}
	if v := os.Getenv("ZPLSTUDIO_CORS_ORIGINS"); strings.TrimSpace(v) != "" {
		for origin := range strings.SplitSeq(v, ",") {
			origin = strings.TrimSpace(origin)
			if origin != "" {
				cfg.CORSOrigins = append(cfg.CORSOrigins, origin)
			}
		}
	}
	if v := os.Getenv("ZPLSTUDIO_LOG_LEVEL"); v != "" {
		level, err := parseLevel(v)
		if err != nil {
			return Config{}, err
		}
		cfg.LogLevel = level
	}
	return cfg, nil
}

func (c Config) normalized() Config {
	if c.Port == 0 {
		c.Port = defaultPort
	}
	if c.MaxBodyBytes == 0 {
		c.MaxBodyBytes = defaultMaxBodyBytes
	}
	if c.Timeout == 0 {
		c.Timeout = defaultTimeout
	}
	if c.MaxLabels == 0 {
		c.MaxLabels = defaultMaxLabels
	}
	if c.MaxPixels == 0 {
		c.MaxPixels = defaultMaxPixels
	}
	if c.MaxConcurrency == 0 {
		c.MaxConcurrency = defaultMaxConcurrency()
	}
	return c
}

func parseLevel(s string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("ZPLSTUDIO_LOG_LEVEL must be debug, info, warn or error")
	}
}

func parseBytes(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	mult := int64(1)
	switch {
	case strings.HasSuffix(s, "KB"):
		mult = 1 << 10
		s = strings.TrimSuffix(s, "KB")
	case strings.HasSuffix(s, "MB"):
		mult = 1 << 20
		s = strings.TrimSuffix(s, "MB")
	case strings.HasSuffix(s, "GB"):
		mult = 1 << 30
		s = strings.TrimSuffix(s, "GB")
	}
	n, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if err != nil {
		return 0, err
	}
	return n * mult, nil
}
