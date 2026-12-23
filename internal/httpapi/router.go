package httpapi

import (
	"log/slog"

	"github.com/gin-gonic/gin"
)

func NewRouter(log *slog.Logger, checkers map[string]HealthChecker) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)

	r := gin.New()
	r.Use(gin.Recovery())

	healthHandler := NewHealthHandlers(log, checkers)
	r.GET("/healthz", healthHandler.Healthz)

	return r
}
