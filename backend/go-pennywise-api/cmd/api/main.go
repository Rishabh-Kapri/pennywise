package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/Rishabh-Kapri/pennywise/backend/go-pennywise-api/internal/config"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/factory"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/logger"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/otelSDK"
	"github.com/Rishabh-Kapri/pennywise/backend/shared/utils"
)

// workerShutdownTimeout is a little over the job worker's own 30s, so it can
// report its result first.
const workerShutdownTimeout = 35 * time.Second

func main() {
	config := config.Load()
	logger.Setup(config.ServiceName)
	if err := configurePreview(&config); err != nil {
		logger.Fatal("preview configuration", "error", err)
	}
	ctx := utils.WithInternalAuthToken(
		utils.WithLocalService(context.Background(), config.ServiceName),
		config.InternalAuthToken,
	)
	appCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	otelConfig := otelSDK.Load()
	tel, err := otelSDK.NewTelemetry(ctx, *otelConfig)
	if err != nil {
		logger.Fatal("error while otel setup", "error", err)
	}
	defer func() {
		if err := tel.Shutdown(ctx); err != nil {
			logger.Fatal("otel shutdown error", "error", err)
		}
	}()

	// The repository ports; DATABASE_DRIVER picks the adapter behind them.
	database, err := factory.ConnectDB(ctx, factory.Config{Driver: config.DatabaseDriver, URL: config.DatabaseURL})
	if err != nil {
		logger.Fatal("error opening database", "error", err)
	}
	defer database.Close()
	logger.Logger(ctx).Info("connected to database")

	redisClient := redis.NewClient(redisOptions(ctx, config.RedisURL))
	defer redisClient.Close()

	jobs, err := factory.ConnectJob(ctx, factory.JobConfig{
		Driver:    config.JobDriver,
		BrokerURL: config.JobBrokerURL,
		StoreURL:  config.JobStoreURL,
		RedisURL:  config.RedisURL,
	})
	if err != nil {
		logger.Fatal("connect job queue", "error", err)
	}
	if jobs == nil {
		jobs = &factory.JobConn{} // JOB_DRIVER is unset
	}
	defer jobs.Close()

	app := newApp(ctx, config, database, redisClient, jobs)
	app.telemetryName = otelConfig.ServiceName
	// Imports read in-process before jobs were cut off by the restart.
	app.statements.Jobs.FailInterrupted(appCtx)
	router := app.newRouter(ctx)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)

	app.startListeners(appCtx)
	go app.runScheduler(appCtx)
	workerFailed, workerDone := app.startWorker(appCtx)

	port := os.Getenv("PORT")
	if port == "" {
		port = "5151"
	}
	go func() {
		if err := router.Run("0.0.0.0:" + port); err != nil && err != http.ErrServerClosed {
			logger.Logger(ctx).Error("http server error", "error", err)
		}
	}()

	select {
	case <-quit:
	case err := <-workerFailed:
		logger.Logger(ctx).Error("unexpected worker error", "error", err)
	}
	cancel()
	logger.Logger(ctx).Info("server shutdown")

	// Let running jobs finish before the deferred Close calls.
	select {
	case <-workerDone:
	case <-time.After(workerShutdownTimeout):
		logger.Logger(ctx).Error("job worker didn't stop in time")
	}
}

func redisOptions(ctx context.Context, url string) *redis.Options {
	if url == "" {
		return &redis.Options{Addr: "localhost:6379"}
	}
	options, err := redis.ParseURL(url)
	if err != nil {
		logger.Logger(ctx).Error("invalid redis url", "error", err)
		panic(err)
	}
	return options
}
