package api

import (
	"context"
	"errors"
	"strings"

	"github.com/alina965/moderation-service/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type UserAuthorizer interface {
	Authorize(context.Context, string) (uuid.UUID, error)
}

func AuthMiddleware(user UserAuthorizer) gin.HandlerFunc {
	return func(c *gin.Context) {

		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(c.Request.Header.Values("Authorization")) != 1 || len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			fail(c, 401, "UNAUTHORIZED", "Требуется авторизация")
			return
		}
		id, err := user.Authorize(c.Request.Context(), parts[1])
		if err != nil {
			var remote *domain.RemoteError
			if errors.As(err, &remote) && (remote.Code == "UNAUTHORIZED" || remote.Code == "SESSION_REVOKED" || remote.Code == "SESSION_EXPIRED") && remote.Status == 401 {
				fail(c, 401, remote.Code, "Требуется действующая сессия")
				return
			}
			if errors.As(err, &remote) && remote.Status == 403 && remote.Code == "FORBIDDEN" {
				fail(c, 403, "FORBIDDEN", "Недостаточно прав")
				return
			}
			unavailable(c)
			return
		}
		c.Set("moderator_id", id)
		c.Next()

	}
}

func RecoveryMiddleware() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, _ any) {
		fail(c, 500, "INTERNAL_ERROR", "Внутренняя ошибка сервера")
	})
}

func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		id := "req_" + uuid.NewString()
		c.Set("request_id", id)
		c.Header("X-Request-ID", id)
		c.Header("Cache-Control", "no-store")
		c.Next()
	}
}
