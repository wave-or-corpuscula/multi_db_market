package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type HealthChecker interface {
	Ping(ctx context.Context) error
}

type HealthHandler struct {
	log      *slog.Logger
	checkers map[string]HealthChecker
}

func NewHealthHandlers(log *slog.Logger, checkers map[string]HealthChecker) *HealthHandler {
	return &HealthHandler{
		log:      log.With(slog.String("component", "health_handler")),
		checkers: checkers,
	}
}

func (h *HealthHandler) Healthz(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	details := make(map[string]string, len(h.checkers))
	status := http.StatusOK

	wg := &sync.WaitGroup{}
	mu := sync.Mutex{}

	for name, checker := range h.checkers {
		wg.Go(func() {
			err := checker.Ping(ctx)

			mu.Lock()
			defer mu.Unlock()

			if err != nil {
				h.log.ErrorContext(ctx, "health check failed", slog.String("dependency", name), slog.Any("error", err))
				details[name] = "unhealthy"
				status = http.StatusServiceUnavailable
				return
			}
			details[name] = "ok"
		})
	}

	wg.Wait()

	c.JSON(status, gin.H{
		"status":  http.StatusText(status),
		"details": details,
	})
}
