package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/auth"
	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/chart"
	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/config"
	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/ephemeris"
	"github.com/anshumanpatil/jyotish-api/jyotish-golang-api/internal/server"
	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load configuration", "error", err)
		os.Exit(1)
	}

	logger := newLogger(cfg.Environment)
	var authHandler *auth.Handler
	if cfg.DBHost != "" {
		mysqlConfig := mysql.NewConfig()
		mysqlConfig.User, mysqlConfig.Passwd, mysqlConfig.Net = cfg.DBUser, cfg.DBPassword, "tcp"
		mysqlConfig.Addr, mysqlConfig.DBName, mysqlConfig.ParseTime = cfg.DBHost, cfg.DBName, true
		db, err := sql.Open("mysql", mysqlConfig.FormatDSN())
		if err != nil {
			logger.Error("open database", "error", err)
			os.Exit(1)
		}
		defer db.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		err = db.PingContext(ctx)
		store := auth.NewSQLStore(db)
		if err == nil {
			err = store.Migrate(ctx)
		}
		cancel()
		if err != nil {
			logger.Error("initialize database", "error", err)
			os.Exit(1)
		}
		authHandler, err = auth.NewHandler(store, logger, cfg.AuthCookieSecure)
		if err != nil {
			logger.Error("initialize authentication", "error", err)
			os.Exit(1)
		}
	} else {
		logger.Warn("DB_HOST is not set; authentication is unavailable. Configure MySQL using backend/.env.example and restart the API")
	}
	calculator := chart.NewSwissCalculator(ephemeris.NewSwissProvider(cfg.EphemerisPath))
	if cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	} else {
		gin.SetMode(gin.DebugMode)
	}

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           server.NewRouter(logger, calculator, authHandler),
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
	}

	serverErrors := make(chan error, 1)
	go func() {
		logger.Info("starting HTTP server", "address", cfg.HTTPAddr, "environment", cfg.Environment)
		serverErrors <- httpServer.ListenAndServe()
	}()

	shutdownContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-serverErrors:
		if !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server stopped unexpectedly", "error", err)
			os.Exit(1)
		}
	case <-shutdownContext.Done():
		ctx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()

		if err := httpServer.Shutdown(ctx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			os.Exit(1)
		}
		logger.Info("HTTP server shut down")
	}
}

func newLogger(environment string) *slog.Logger {
	options := &slog.HandlerOptions{Level: slog.LevelInfo}
	if environment == "production" {
		return slog.New(slog.NewJSONHandler(os.Stdout, options))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, options))
}
