package server

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/auth"
	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/chart"
	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/httpapi"
	"github.com/gin-gonic/gin"
)

func NewRouter(logger *slog.Logger, calculator chart.Calculator, authHandlers ...*auth.Handler) *gin.Engine {
	router := gin.New()
	router.HandleMethodNotAllowed = true
	router.Use(requestLogger(logger), gin.CustomRecovery(func(c *gin.Context, recovered any) {
		logger.Error("HTTP handler panic", "error", recovered)
		httpapi.WriteInternalError(c)
	}))
	router.NoMethod(func(c *gin.Context) {
		httpapi.WriteError(c, http.StatusMethodNotAllowed, "Method Not Allowed", nil)
	})
	router.NoRoute(func(c *gin.Context) {
		httpapi.WriteError(c, http.StatusNotFound, "Not Found", nil)
	})
	httpapi.NewAPIHandler(calculator, logger).RegisterRoutes(router)
	if len(authHandlers) > 0 && authHandlers[0] != nil {
		authHandlers[0].RegisterRoutes(router)
	} else {
		unavailable := func(c *gin.Context) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Authentication is not configured"})
		}
		router.POST("/api/auth/login", unavailable)
		router.POST("/api/auth/register", unavailable)
		router.POST("/api/auth/logout", unavailable)
		router.GET("/api/auth/me", unavailable)
	}
	return router
}

func requestLogger(logger *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		startedAt := time.Now()
		c.Next()

		logger.Info(
			"HTTP request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration", time.Since(startedAt),
			"client_ip", c.ClientIP(),
		)
	}
}
