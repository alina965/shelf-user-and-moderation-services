package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/alina965/moderation-service/internal/domain"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ModerationService interface {
	GetSubmission(context.Context, int64) (*domain.Submission, error)
	Queue(context.Context, string, int, string) (*domain.Queue, error)
	Decide(context.Context, int64, uuid.UUID, domain.Decision) (*domain.Audit, error)
}

type ModerationHandler struct{ service ModerationService }

func NewModerationHandler(service ModerationService) *ModerationHandler {
	return &ModerationHandler{service: service}
}

func (h *ModerationHandler) GetSubmission(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil || id <= 0 {
		fail(c, 400, "INVALID_REQUEST", "Некорректный ID заявки")
		return
	}
	submission, err := h.service.GetSubmission(c.Request.Context(), id)
	if errors.Is(err, domain.ErrSubmissionNotFound) {
		fail(c, 404, "SUBMISSION_NOT_FOUND", "Ожидающая заявка не найдена")
		return
	}
	if err != nil {
		unavailable(c)
		return
	}
	c.JSON(200, submission)
}

func (h *ModerationHandler) Queue(c *gin.Context) {
	status := c.DefaultQuery("status", "pending")
	if status != "pending" {
		fail(c, 400, "INVALID_STATUS", "Некорректный статус заявки")
		return
	}
	limit := 20
	if values, present := c.Request.URL.Query()["limit"]; present {
		var err error
		limit, err = strconv.Atoi(values[0])
		if err != nil {
			fail(c, 400, "INVALID_LIMIT", "Размер страницы должен быть от 1 до 20")
			return
		}
	}
	if limit < 1 || limit > 20 {
		fail(c, 400, "INVALID_LIMIT", "Размер страницы должен быть от 1 до 20")
		return
	}
	if len(c.Query("cursor")) > 4096 {
		fail(c, 400, "INVALID_CURSOR", "Некорректный курсор")
		return
	}
	result, err := h.service.Queue(c.Request.Context(), status, limit, c.Query("cursor"))
	if err != nil {
		var remote *domain.RemoteError
		if errors.As(err, &remote) && remote.Status == 400 && remote.Code == "INVALID_CURSOR" {
			fail(c, 400, "INVALID_CURSOR", "Некорректный курсор")
			return
		}
		unavailable(c)
		return
	}
	c.JSON(200, result)
}

func (h *ModerationHandler) Decide(c *gin.Context) {
	submission, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil || submission <= 0 {
		fail(c, 400, "INVALID_REQUEST", "Некорректный ID заявки")
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1024*1024)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	var decision domain.Decision
	if decoder.Decode(&decision) != nil {
		fail(c, 400, "INVALID_JSON", "Некорректное тело запроса")
		return
	}
	var extra any
	if !errors.Is(decoder.Decode(&extra), io.EOF) {
		fail(c, 400, "INVALID_JSON", "Ожидается один JSON-объект")
		return
	}
	if !decision.Validate() {
		fail(c, 400, "INVALID_DECISION", "Укажите approve/reject, причину отказа и только один вариант раздела")
		return
	}
	moderator, _ := c.Get("moderator_id")
	audit, err := h.service.Decide(c.Request.Context(), submission, moderator.(uuid.UUID), decision)
	if errors.Is(err, domain.ErrConflict) {
		fail(c, 409, "DECISION_CONFLICT", "Для заявки уже сохранено другое решение")
		return
	}
	if err != nil {
		unavailable(c)
		return
	}
	if audit.State == "pending" {
		c.Header("Retry-After", "3")
		c.JSON(202, gin.H{"operation_id": audit.OperationID, "status": "processing"})
		return
	}
	if audit.State == "failed" {
		var result domain.APIError
		if json.Unmarshal(audit.Result, &result) != nil {
			unavailable(c)
			return
		}
		fail(c, *audit.ResponseStatus, result.Code, result.Message)
		return
	}
	c.Data(200, "application/json; charset=utf-8", audit.Result)
}
