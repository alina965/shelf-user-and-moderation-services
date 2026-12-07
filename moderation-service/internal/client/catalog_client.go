package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"

	"github.com/alina965/moderation-service/internal/domain"
	"github.com/google/uuid"
)

type CatalogClient struct{ *HTTPClient }

func NewCatalogClient(address, token string) (*CatalogClient, error) {
	httpClient, err := NewHTTPClient(address, token)
	if err != nil {
		return nil, err
	}
	return &CatalogClient{HTTPClient: httpClient}, nil
}

func (c *CatalogClient) Queue(ctx context.Context, status string, limit int, cursor string) (*domain.Queue, error) {
	q := url.Values{"status": {status}, "limit": {fmt.Sprint(limit)}}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	var result domain.Queue
	if err := c.Call(ctx, "GET", "/internal/catalog/submissions?"+q.Encode(), nil, &result); err != nil {
		return nil, err
	}
	if result.Items == nil || len(result.Items) > limit {
		return nil, errors.New("invalid catalog queue")
	}
	for _, item := range result.Items {
		if item.ID == uuid.Nil || item.AuthorID == uuid.Nil || item.Title == "" || item.Status != status || item.CreatedAt.IsZero() {
			return nil, errors.New("invalid catalog submission")
		}
	}
	return &result, nil
}

func (c *CatalogClient) Resolve(ctx context.Context, a *domain.Audit) (*domain.Result, error) {
	var response domain.CatalogResult
	err := c.Call(ctx, "GET", "/internal/catalog/decision-operations/"+a.OperationID.String(), nil, &response)
	if err != nil {
		var remote *domain.RemoteError
		if !errors.As(err, &remote) || remote.Status != 404 || remote.Code != "OPERATION_NOT_FOUND" {
			return nil, errors.New("catalog operation lookup unavailable")
		}
		var decision domain.Decision
		if err := json.Unmarshal(a.Request, &decision); err != nil {
			return nil, err
		}
		payload := struct {
			OperationID uuid.UUID `json:"operation_id"`
			ModeratorID uuid.UUID `json:"moderator_id"`
			domain.Decision
		}{a.OperationID, a.ModeratorID, decision}
		if err := c.Call(ctx, "POST", "/internal/catalog/submissions/"+a.SubmissionID.String()+"/decision", payload, &response); err != nil {
			return nil, err
		}
	}
	var decision domain.Decision
	if err := json.Unmarshal(a.Request, &decision); err != nil {
		return nil, err
	}
	want := "approved"
	if decision.Action == "reject" {
		want = "rejected"
	}
	if response.OperationID != a.OperationID || response.SubmissionID != a.SubmissionID || response.Status != want {
		return nil, errors.New("catalog result does not match operation")
	}
	if want == "approved" && (response.ObjectID == nil || *response.ObjectID == uuid.Nil || response.CategoryID == nil || *response.CategoryID == uuid.Nil) {
		return nil, errors.New("invalid approval result")
	}
	if want == "rejected" && (response.ObjectID != nil || response.CategoryID != nil) {
		return nil, errors.New("invalid rejection result")
	}
	return &response.Result, nil
}
