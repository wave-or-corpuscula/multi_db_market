package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	_ "os"
	"strconv"
	"time"
)

type HTTPConfig struct {
	HTTPAddr        string
	LogLevel        string
	ShutdownTimeout time.Duration
}

var (
	DefaultHTTPAddr        = ":8080"
	DefaultLogLevel        = "info"
	DefaultShutdownTimeout = 10 * time.Second
)

type PostgresConfig struct {
	PostgresDB              string
	PostgresUser            string
	PostgresPassword        string
	PostgresPort            string
	PostgresHost            string
	PostgresMaxConns        int
	PostgresMinConns        int
	PostgresMaxConnLifetime time.Duration
	PostgresMaxConnIdleTime time.Duration
}

var (
	DefaultPostgresHost            = "localhost"
	DefaultPostgresMaxConns        = 10
	DefaultPostgresMinConns        = 2
	DefaultPostgresMaxConnLifetime = 30 * time.Minute
	DefaultPostgresMaxConnIdleTime = 5 * time.Minute
)

type Config struct {
	HTTPConfig
	PostgresConfig
}

var (
	ErrDBIsRequired       = errors.New("database name is required")
	ErrUserIsRequired     = errors.New("user is required")
	ErrPasswordIsRequired = errors.New("password is required")
	ErrPortIsRequired     = errors.New("port is required")
)

func Load() (Config, error) {
	var config Config

	config.PostgresDB = os.Getenv("POSTGRES_DB")
	if len(config.PostgresDB) == 0 {
		return Config{}, ErrDBIsRequired
	}

	config.PostgresUser = os.Getenv("POSTGRES_USER")
	if len(config.PostgresUser) == 0 {
		return Config{}, ErrUserIsRequired
	}

	config.PostgresPassword = os.Getenv("POSTGRES_PASSWORD")
	if len(config.PostgresPassword) == 0 {
		return Config{}, ErrPasswordIsRequired
	}

	config.PostgresPort = os.Getenv("POSTGRES_PORT")
	if len(config.PostgresPort) == 0 {
		return Config{}, ErrPortIsRequired
	}

	var err error

	config.PostgresHost = getEnvDefault("POSTGRES_HOST", DefaultPostgresHost)
	config.PostgresMaxConns, err = parseEnvIntDefault("POSTGRES_MAX_CONNS", DefaultPostgresMaxConns)
	if err != nil {
		return Config{}, fmt.Errorf("failed to parse POSTGRES_MAX_CONNS: %w", err)
	}
	config.PostgresMinConns, err = parseEnvIntDefault("POSTGRES_MIN_CONNS", DefaultPostgresMinConns)
	if err != nil {
		return Config{}, fmt.Errorf("failed to parse POSTGRES_MIN_CONNS: %w", err)
	}
	config.PostgresMaxConnLifetime, err = parseEnvDurationDefault("POSTGRES_MAX_CONN_LIFETIME", DefaultPostgresMaxConnLifetime)
	if err != nil {
		return Config{}, fmt.Errorf("failed to parse POSTGRES_MAX_CONN_LIFETIME: %w", err)
	}
	config.PostgresMaxConnIdleTime, err = parseEnvDurationDefault("POSTGRES_MAX_CONN_IDLE_TIME", DefaultPostgresMaxConnIdleTime)
	if err != nil {
		return Config{}, fmt.Errorf("failed to parse POSTGRES_MAX_CONN_IDLE_TIME: %w", err)
	}

	config.HTTPAddr = getEnvDefault("HTTP_ADDR", DefaultHTTPAddr)
	config.LogLevel = getEnvDefault("LOG_LEVEL", DefaultLogLevel)
	config.ShutdownTimeout, err = parseEnvDurationDefault("SHUTDOWN_TIMEOUT", DefaultShutdownTimeout)
	if err != nil {
		return Config{}, fmt.Errorf("failed to parse SHUTDOWN_TIMEOUT: %w", err)
	}

	return config, nil
}

func (c PostgresConfig) DSN() string {
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(c.PostgresUser, c.PostgresPassword),
		Host:   net.JoinHostPort(c.PostgresHost, c.PostgresPort),
		Path:   c.PostgresDB,
	}

	return u.String()
}

func getEnvDefault(key string, def string) string {
	if val, exists := os.LookupEnv(key); exists {
		return val
	}

	return def
}

func parseEnvIntDefault(key string, def int) (int, error) {
	if val, exists := os.LookupEnv(key); exists {
		if valInt, err := strconv.Atoi(val); err != nil {
			return 0, err
		} else {
			return valInt, err
		}
	}

	return def, nil
}

func parseEnvDurationDefault(key string, def time.Duration) (time.Duration, error) {
	if val, exists := os.LookupEnv(key); exists {
		if valDur, err := time.ParseDuration(val); err != nil {
			return time.Duration(0), err
		} else {
			return valDur, nil
		}
	}

	return def, nil
}
