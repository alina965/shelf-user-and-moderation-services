package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	domain2 "github.com/alina965/user-service/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type AuthService interface {
	GetProfile(ctx context.Context, ownerID, viewerID uuid.UUID) (*domain2.PublicProfile, error)
	SearchUsers(ctx context.Context, query string, limit int, cursor string) (*domain2.UserSearchResponse, error)
	Logout(ctx context.Context, userID, sessionID uuid.UUID) error
	Register(ctx context.Context, email, password, passwordConfirmation, username string) (*domain2.RegisterResponse, error)
	Login(ctx context.Context, identifier, password string) (*domain2.LoginResponse, error)
	Refresh(ctx context.Context, token string) (*domain2.RefreshResponse, error)
	GetMe(ctx context.Context, userID uuid.UUID) (*domain2.UserResponse, error)
}

func (h *AuthHandler) GetProfile(c *gin.Context) {
	ownerID, err := uuid.Parse(c.Param("id"))
	if err != nil || ownerID == uuid.Nil {
		writeServiceError(c, domain2.ErrProfileNotFound)
		return
	}
	viewerID := uuid.Nil
	if value := c.GetString("userID"); value != "" {
		viewerID, err = uuid.Parse(value)
		if err != nil {
			writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется авторизация")
			return
		}
	}
	profile, err := h.service.GetProfile(c.Request.Context(), ownerID, viewerID)
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, profile)
}

func (h *AuthHandler) SearchUsers(c *gin.Context) {
	limit := 20
	if values, exists := c.Request.URL.Query()["limit"]; exists {
		var err error
		limit, err = strconv.Atoi(values[0])
		if err != nil {
			writeServiceError(c, domain2.ErrInvalidLimit)
			return
		}
	}
	response, err := h.service.SearchUsers(c.Request.Context(), c.Query("q"), limit, c.Query("cursor"))
	if err != nil {
		writeServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, response)
}

type AuthHandler struct {
	service AuthService
}

func NewAuthHandler(service AuthService) *AuthHandler {
	return &AuthHandler{service: service}
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req domain2.RegisterRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest,
			"INVALID_JSON", "Некорректное тело запроса")
		return
	}

	response, err := h.service.Register(c.Request.Context(), req.Email, req.Password, req.PasswordConfirmation, req.Username)
	if err != nil {
		writeServiceError(c, err)
		return
	}

	c.JSON(http.StatusCreated, response)
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req domain2.LoginRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest,
			"INVALID_JSON", "Некорректное тело запроса")
		return
	}

	response, err := h.service.Login(c.Request.Context(), req.Identifier, req.Password)
	if err != nil {
		writeServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, response)
}

func (h *AuthHandler) Refresh(c *gin.Context) {
	var req domain2.RefreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeError(c, http.StatusBadRequest,
			"INVALID_JSON", "Некорректное тело запроса")
		return
	}

	response, err := h.service.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		writeServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, response)
}

func (h *AuthHandler) GetMe(c *gin.Context) {
	value, exists := c.Get("userID")
	userIDStr, ok := value.(string)

	if !exists || !ok {
		writeError(c, http.StatusUnauthorized,
			"UNAUTHORIZED", "Требуется авторизация")
		return
	}

	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		writeError(c, http.StatusUnauthorized,
			"UNAUTHORIZED", "Требуется авторизация")
		return
	}

	user, err := h.service.GetMe(c.Request.Context(), userID)
	if err != nil {
		writeServiceError(c, err)
		return
	}

	c.JSON(http.StatusOK, user)
}

func writeError(c *gin.Context, status int, code, message string) {
	requestID := ensureRequestID(c)
	c.AbortWithStatusJSON(status, gin.H{
		"request_id": requestID,
		"error": gin.H{
			"code":    code,
			"message": message,
		},
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	userID, userErr := uuid.Parse(c.GetString("userID"))
	sessionID, sessionErr := uuid.Parse(c.GetString("sessionID"))
	if userErr != nil || sessionErr != nil {
		writeError(c, http.StatusUnauthorized, "UNAUTHORIZED", "Требуется авторизация")
		return
	}
	if err := h.service.Logout(c.Request.Context(), userID, sessionID); err != nil {
		writeServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeServiceError(c *gin.Context, err error) {
	var validation *domain2.ValidationError
	if errors.As(err, &validation) {
		status, code, message := http.StatusBadRequest, "INVALID_REGISTRATION", "Некорректные данные регистрации"
		if errors.Is(err, domain2.ErrInvalidLogin) {
			code, message = "INVALID_LOGIN", "Некорректные данные входа"
		}
		if errors.Is(err, domain2.ErrAccountExists) {
			status, code, message = http.StatusConflict, "ACCOUNT_EXISTS", "Email или имя пользователя уже заняты"
		}
		c.AbortWithStatusJSON(status, gin.H{"request_id": ensureRequestID(c), "error": gin.H{
			"code": code, "message": message, "fields": validation.Fields,
		}})
		return
	}
	switch {
	case errors.Is(err, domain2.ErrAccessCheckUnavailable):
		writeError(c, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Проверка доступа временно недоступна")
	case errors.Is(err, domain2.ErrProfileNotFound):
		writeError(c, http.StatusNotFound, "PROFILE_NOT_FOUND", "Профиль не найден")
	case errors.Is(err, domain2.ErrQueryRequired):
		writeError(c, http.StatusBadRequest, "QUERY_REQUIRED", "Укажите имя для поиска")
	case errors.Is(err, domain2.ErrQueryTooShort):
		writeError(c, http.StatusBadRequest, "QUERY_TOO_SHORT", "Введите не менее двух символов")
	case errors.Is(err, domain2.ErrInvalidLimit):
		writeError(c, http.StatusBadRequest, "INVALID_LIMIT", "Размер страницы должен быть от 1 до 20")
	case errors.Is(err, domain2.ErrInvalidCursor):
		writeError(c, http.StatusBadRequest, "INVALID_CURSOR", "Некорректный курсор страницы")
	case errors.Is(err, domain2.ErrLoginLocked):
		writeError(c, http.StatusTooManyRequests, "LOGIN_LOCKED", "Вход по этому идентификатору заблокирован на 1 час")
	case errors.Is(err, domain2.ErrInvalidLogin):
		writeError(c, http.StatusBadRequest, "INVALID_LOGIN", "Некорректный email, имя пользователя или пароль")
	case errors.Is(err, domain2.ErrSessionRevoked):
		writeError(c, http.StatusUnauthorized, "SESSION_REVOKED", "Сессия отозвана")
	case errors.Is(err, domain2.ErrSessionExpired):
		writeError(c, http.StatusUnauthorized, "SESSION_EXPIRED", "Срок сессии истёк")
	case errors.Is(err, domain2.ErrSessionUnavailable):
		writeError(c, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "Проверка сессии временно недоступна")
	case errors.Is(err, domain2.ErrInvalidRegistration):
		writeError(c, http.StatusBadRequest,
			"INVALID_REGISTRATION", "Некорректные данные регистрации")

	case errors.Is(err, domain2.ErrAccountExists):
		writeError(c, http.StatusConflict,
			"ACCOUNT_EXISTS", "Email или имя пользователя уже заняты")

	case errors.Is(err, domain2.ErrBadCredentials):
		writeError(c, http.StatusUnauthorized,
			"BAD_CREDENTIALS", "Неверный логин или пароль")

	case errors.Is(err, domain2.ErrInvalidRefreshToken),
		errors.Is(err, domain2.ErrRefreshTokenNotFound):
		writeError(c, http.StatusUnauthorized,
			"INVALID_REFRESH_TOKEN", "Недействительный refresh-токен")

	case errors.Is(err, domain2.ErrUserNotFound):
		writeError(c, http.StatusUnauthorized,
			"UNAUTHORIZED", "Требуется авторизация")

	default:
		writeError(c, http.StatusInternalServerError,
			"INTERNAL_ERROR", "Внутренняя ошибка сервера")
	}
}
