package api

import (
	"github.com/alina965/moderation-service/internal/domain"
	"github.com/gin-gonic/gin"
)

func fail(c *gin.Context, status int, code, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": domain.APIError{Code: code, Message: message}, "request_id": c.GetString("request_id")})
}

func unavailable(c *gin.Context) {
	fail(c, 503, "SERVICE_UNAVAILABLE", "Обязательная зависимость временно недоступна")
}
