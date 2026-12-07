package api

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
)

type DatabasePinger interface{ Ping(context.Context) error }

type HealthHandler struct{ db DatabasePinger }

func NewHealthHandler(db DatabasePinger) *HealthHandler { return &HealthHandler{db: db} }
func (h *HealthHandler) Health(c *gin.Context)          { c.JSON(200, gin.H{"status": "ok"}) }
func (h *HealthHandler) Ready(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()
	if h.db.Ping(ctx) != nil {
		unavailable(c)
		return
	}
	c.JSON(200, gin.H{"status": "ready"})
}
