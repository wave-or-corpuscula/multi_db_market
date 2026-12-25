package config

import (
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	code := m.Run()
	os.Exit(code)
}

func TestLoad(t *testing.T) {
	os.Clearenv()

	tests := []struct {
		name          string
		envs          map[string]string
		expectedEnvs  map[string]any
		expectedError error
	}{
		{
			name: "ok",
			envs: map[string]string{
				"POSTGRES_DB":                 "testdb",
				"POSTGRES_USER":               "testuser",
				"POSTGRES_PASSWORD":           "testsecret",
				"POSTGRES_PORT":               "5555",
				"POSTGRES_MAX_CONNS":          "20",
				"POSTGRES_MIN_CONNS":          "10",
				"POSTGRES_MAX_CONN_LIFETIME":  "10m",
				"POSTGRES_MAX_CONN_IDLE_TIME": "1m",
				"HTTP_ADDR":                   ":9090",
				"LOG_LEVEL":                   "debug",
				"SHUTDOWN_TIMEOUT":            "5s",
			},
			expectedEnvs: map[string]any{
				"POSTGRES_DB":                 "testdb",
				"POSTGRES_USER":               "testuser",
				"POSTGRES_PASSWORD":           "testsecret",
				"POSTGRES_PORT":               "5555",
				"POSTGRES_MAX_CONNS":          20,
				"POSTGRES_MIN_CONNS":          10,
				"POSTGRES_MAX_CONN_LIFETIME":  time.Minute * 10,
				"POSTGRES_MAX_CONN_IDLE_TIME": time.Minute,
				"HTTP_ADDR":                   ":9090",
				"LOG_LEVEL":                   "debug",
				"SHUTDOWN_TIMEOUT":            5 * time.Second,
			},
			expectedError: nil,
		},
		{
			name:          "no dbname",
			envs:          map[string]string{},
			expectedEnvs:  map[string]any{},
			expectedError: ErrDBIsRequired,
		},
		{
			name: "no user",
			envs: map[string]string{
				"POSTGRES_DB": "testdb",
			},
			expectedEnvs: map[string]any{
				"POSTGRES_DB": "testdb",
			},
			expectedError: ErrUserIsRequired,
		},
		{
			name: "no password",
			envs: map[string]string{
				"POSTGRES_DB":   "testdb",
				"POSTGRES_USER": "testuser",
			},
			expectedEnvs: map[string]any{
				"POSTGRES_DB":   "testdb",
				"POSTGRES_USER": "testuser",
			},
			expectedError: ErrPasswordIsRequired,
		},
		{
			name: "no port",
			envs: map[string]string{
				"POSTGRES_DB":       "testdb",
				"POSTGRES_USER":     "testuser",
				"POSTGRES_PASSWORD": "testsecret",
			},
			expectedEnvs: map[string]any{
				"POSTGRES_DB":       "testdb",
				"POSTGRES_USER":     "testuser",
				"POSTGRES_PASSWORD": "testsecret",
			},
			expectedError: ErrPortIsRequired,
		},
		{
			name: "check defaults",
			envs: map[string]string{
				"POSTGRES_DB":       "testdb",
				"POSTGRES_USER":     "testuser",
				"POSTGRES_PASSWORD": "testsecret",
				"POSTGRES_PORT":     "5555",
			},
			expectedEnvs: map[string]any{
				"POSTGRES_DB":                 "testdb",
				"POSTGRES_USER":               "testuser",
				"POSTGRES_PASSWORD":           "testsecret",
				"POSTGRES_PORT":               "5555",
				"POSTGRES_MAX_CONNS":          DefaultPostgresMaxConns,
				"POSTGRES_MIN_CONNS":          DefaultPostgresMinConns,
				"POSTGRES_MAX_CONN_LIFETIME":  DefaultPostgresMaxConnLifetime,
				"POSTGRES_MAX_CONN_IDLE_TIME": DefaultPostgresMaxConnIdleTime,

				"HTTP_ADDR":        DefaultHTTPAddr,
				"LOG_LEVEL":        DefaultLogLevel,
				"SHUTDOWN_TIMEOUT": DefaultShutdownTimeout,
			},
			expectedError: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for key, val := range tt.envs {
				t.Setenv(key, val)
			}

			cfg, err := Load()
			require.ErrorIs(t, err, tt.expectedError)
			if tt.expectedError != nil {
				return
			}

			require.Equal(t, tt.expectedEnvs["POSTGRES_DB"], cfg.PostgresDB)
			require.Equal(t, tt.expectedEnvs["POSTGRES_USER"], cfg.PostgresUser)
			require.Equal(t, tt.expectedEnvs["POSTGRES_PASSWORD"], cfg.PostgresPassword)
			require.Equal(t, tt.expectedEnvs["POSTGRES_PORT"], cfg.PostgresPort)
			require.Equal(t, tt.expectedEnvs["POSTGRES_MAX_CONNS"], cfg.PostgresMaxConns)
			require.Equal(t, tt.expectedEnvs["POSTGRES_MIN_CONNS"], cfg.PostgresMinConns)
			require.Equal(t, tt.expectedEnvs["POSTGRES_MAX_CONN_LIFETIME"], cfg.PostgresMaxConnLifetime)
			require.Equal(t, tt.expectedEnvs["POSTGRES_MAX_CONN_IDLE_TIME"], cfg.PostgresMaxConnIdleTime)

			require.Equal(t, tt.expectedEnvs["HTTP_ADDR"], cfg.HTTPAddr)
			require.Equal(t, tt.expectedEnvs["LOG_LEVEL"], cfg.LogLevel)
			require.Equal(t, tt.expectedEnvs["SHUTDOWN_TIMEOUT"], cfg.ShutdownTimeout)
		})
	}
}
