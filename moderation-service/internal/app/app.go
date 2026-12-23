package app

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/alina965/moderation-service/internal/api"
	"github.com/alina965/moderation-service/internal/client"
	"github.com/alina965/moderation-service/internal/config"
	"github.com/alina965/moderation-service/internal/repository"
	"github.com/alina965/moderation-service/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	db      *pgxpool.Pool
	server  *http.Server
	service *service.Service
}

func New(ctx context.Context, cfg *config.Config) (*App, error) {
	user, err := client.NewUserClient(cfg.UserServiceURL, cfg.UserServiceToken)
	if err != nil {
		return nil, errors.New("invalid User Service configuration")
	}
	catalog, err := client.NewCatalogClient(cfg.CatalogServiceURL, cfg.CatalogServiceToken)
	if err != nil {
		return nil, errors.New("invalid Catalog Service configuration")
	}
	db, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL configuration")
	}
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = db.Ping(pingCtx)
	cancel()
	if err != nil {
		db.Close()
		return nil, errors.New("PostgreSQL unavailable")
	}
	moderationService := service.NewService(repository.NewAuditRepository(db), catalog)
	handler := api.NewModerationHandler(moderationService)
	health := api.NewHealthHandler(db)
	router := gin.New()
	router.Use(api.RecoveryMiddleware(), api.RequestIDMiddleware())
	router.GET("/health", health.Health)
	router.GET("/ready", health.Ready)
	group := router.Group("/moderation", api.AuthMiddleware(user))
	group.GET("/catalog-submissions", handler.Queue)
	group.GET("/catalog-submissions/:id", handler.GetSubmission)
	group.POST("/catalog-submissions/:id/decision", handler.Decide)
	server := &http.Server{Addr: cfg.Addr, Handler: router, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 60 * time.Second}
	return &App{db: db, server: server, service: moderationService}, nil
}

func (a *App) Close() { a.db.Close() }

func (a *App) Run(ctx context.Context) error {
	workerCtx, cancelWorker := context.WithCancel(context.Background())
	workerDone := make(chan struct{})
	go func() { defer close(workerDone); a.service.RunWorker(workerCtx) }()
	defer func() { cancelWorker(); <-workerDone }()
	done := make(chan error, 1)
	go func() { done <- a.server.ListenAndServe() }()
	log.Printf("Moderation Service listening on %s", a.server.Addr)
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return a.server.Shutdown(shutdownCtx)
}
