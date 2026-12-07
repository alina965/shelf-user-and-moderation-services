package client

import (
	"context"
	"errors"

	"github.com/alina965/moderation-service/internal/domain"
	"github.com/google/uuid"
)

type UserClient struct{ *HTTPClient }

func NewUserClient(address, token string) (*UserClient, error) {
	httpClient, err := NewHTTPClient(address, token)
	if err != nil {
		return nil, err
	}
	return &UserClient{HTTPClient: httpClient}, nil
}

func (c *UserClient) Authorize(ctx context.Context, token string) (uuid.UUID, error) {
	var identity struct {
		Active *bool     `json:"active"`
		UserID uuid.UUID `json:"user_id"`
	}
	if err := c.Call(ctx, "POST", "/internal/auth/introspect", map[string]string{"access_token": token}, &identity); err != nil {
		return uuid.Nil, err
	}
	if identity.Active == nil || (*identity.Active && identity.UserID == uuid.Nil) {
		return uuid.Nil, errors.New("invalid introspection response")
	}
	if !*identity.Active {
		return uuid.Nil, &domain.RemoteError{Status: 401, APIError: domain.APIError{Code: "UNAUTHORIZED", Message: "Требуется действующая сессия"}}
	}
	var permission struct {
		Allowed *bool `json:"allowed"`
	}
	err := c.Call(ctx, "POST", "/internal/auth/permission-check", map[string]string{"access_token": token, "permission": "catalog_submissions.review"}, &permission)
	if err != nil {
		var remote *domain.RemoteError
		if errors.As(err, &remote) && remote.Status == 401 && (remote.Code == "UNAUTHORIZED" || remote.Code == "SESSION_REVOKED" || remote.Code == "SESSION_EXPIRED") {
			return uuid.Nil, err
		}
		return uuid.Nil, errors.New("permission dependency unavailable")
	}
	if permission.Allowed == nil {
		return uuid.Nil, errors.New("invalid permission response")
	}
	if !*permission.Allowed {
		return uuid.Nil, &domain.RemoteError{Status: 403, APIError: domain.APIError{Code: "FORBIDDEN", Message: "Недостаточно прав"}}
	}
	return identity.UserID, nil
}
