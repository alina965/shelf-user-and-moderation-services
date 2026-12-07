package app

import (
	"context"
	"log"
	"net/http"

	api2 "github.com/alina965/user-service/internal/api"
	"github.com/alina965/user-service/internal/auth"
	"github.com/alina965/user-service/internal/config"
	"github.com/alina965/user-service/internal/friendship"
	"github.com/alina965/user-service/internal/interservice"
	"github.com/alina965/user-service/internal/jwt"
	repository2 "github.com/alina965/user-service/internal/repository"
	"github.com/alina965/user-service/internal/security"
	"github.com/gin-gonic/gin"

	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	db     *pgxpool.Pool
	server *http.Server
}

func New(config *config.Config) (*App, error) {
	ctx := context.Background()
	db, err := pgxpool.New(ctx, config.DatabaseURL)
	if err != nil {
		return nil, err
	}

	userRepo := repository2.NewUserRepository(db)
	tokenRepo := repository2.NewRefreshTokenRepository(db)
	attemptsRepo := repository2.NewLoginAttemptsRepository(db)
	hasher := security.NewPasswordHasher()
	jwtService := jwt.NewJWTService([]byte(config.JwtSecret), config.AccessTokenTTL)
	userService := auth.NewAuthService(hasher, jwtService, tokenRepo, userRepo, attemptsRepo, config.RefreshTokenTTL)
	authHandler := api2.NewAuthHandler(userService)
	friendshipHandler := api2.NewFriendshipHandler(friendship.NewService(repository2.NewFriendshipRepository(db)))
	internalHandler := api2.NewInternalHandler(interservice.NewService(repository2.NewInternalRepository(db), jwtService))
	healthHandler := api2.NewHealthHandler(db)

	router := gin.Default()
	router.Use(api2.RequestIDMiddleware())
	router.GET("/health", healthHandler.Health)
	router.GET("/ready", healthHandler.Ready)

	router.POST("/auth/register", authHandler.Register)
	router.POST("/auth/login", authHandler.Login)
	router.POST("/auth/refresh", authHandler.Refresh)
	router.GET("/users/me", api2.AuthMiddleware(jwtService, userService), authHandler.GetMe)
	router.GET("/users", authHandler.SearchUsers)
	router.GET("/users/:id", api2.OptionalAuthMiddleware(jwtService, userService), authHandler.GetProfile)
	router.POST("/auth/logout", api2.AuthMiddleware(jwtService, userService), authHandler.Logout)
	router.POST("/users/:id/friend-requests", api2.AuthMiddleware(jwtService, userService), friendshipHandler.Send)
	router.GET("/friend-requests", api2.AuthMiddleware(jwtService, userService), friendshipHandler.Requests)
	router.POST("/friend-requests/:id/accept", api2.AuthMiddleware(jwtService, userService), friendshipHandler.Accept)
	router.DELETE("/friend-requests/:id", api2.AuthMiddleware(jwtService, userService), friendshipHandler.Dismiss)
	router.DELETE("/users/me/friends/:user_id", api2.AuthMiddleware(jwtService, userService), friendshipHandler.Remove)
	router.GET("/users/:id/friends", api2.OptionalAuthMiddleware(jwtService, userService), friendshipHandler.Friends)
	router.PUT("/users/me/blocks/:user_id", api2.AuthMiddleware(jwtService, userService), friendshipHandler.Block)
	router.DELETE("/users/me/blocks/:user_id", api2.AuthMiddleware(jwtService, userService), friendshipHandler.Unblock)
	router.GET("/users/me/blocks", api2.AuthMiddleware(jwtService, userService), friendshipHandler.Blocks)
	internal := router.Group("/internal", api2.ServiceAuthMiddleware(config.InternalServiceTokens))
	internal.POST("/auth/introspect", internalHandler.Introspect)
	internal.POST("/auth/permission-check", api2.RequireServices("moderation"), internalHandler.CheckPermission)
	internal.POST("/users/access-check", api2.RequireServices("collection", "community"), internalHandler.AccessChecks)
	internal.POST("/users/previews", internalHandler.Previews)
	internal.GET("/users/:id/blocked-user-ids", api2.RequireServices("community"), internalHandler.BlockedIDs)

	return &App{db: db, server: &http.Server{Addr: config.Addr, Handler: router}}, nil
}

func (a *App) Run() error {
	log.Println("Server started on " + a.server.Addr)
	return a.server.ListenAndServe()
}

func (a *App) Shutdown(ctx context.Context) error {
	_ = a.server.Shutdown(ctx)
	a.db.Close()
	return nil
}
