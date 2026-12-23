package client

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sort"
	"strconv"
	"time"

	"github.com/alina965/moderation-service/internal/domain"
	"github.com/google/uuid"
)

type CatalogClient struct{ *HTTPClient }

func NewCatalogClient(address, token string) (*CatalogClient, error) {
	c, err := NewHTTPClient(address, token)
	if err != nil {
		return nil, err
	}
	return &CatalogClient{c}, nil
}

type queueCursor struct {
	Version   int       `json:"v"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	ID        int64     `json:"id"`
}

func (c *CatalogClient) Queue(ctx context.Context, status string, limit int, cursor string) (*domain.Queue, error) {
	var after *queueCursor
	if cursor != "" {
		data, err := base64.RawURLEncoding.DecodeString(cursor)
		after = &queueCursor{}
		if err != nil || json.Unmarshal(data, after) != nil || after.Version != 1 || after.Status != status || after.ID <= 0 || after.CreatedAt.IsZero() {
			return nil, &domain.RemoteError{Status: 400, APIError: domain.APIError{Code: "INVALID_CURSOR"}}
		}
	}
	result, err := c.pendingSubmissions(ctx)
	if err != nil {
		return nil, err
	}

	sort.Slice(result.Items, func(i, j int) bool {
		a, b := result.Items[i], result.Items[j]
		if a.CreatedAt.Equal(b.CreatedAt) {
			return a.ID < b.ID
		}
		return a.CreatedAt.Before(b.CreatedAt)
	})
	items := make([]domain.Submission, 0)
	for _, item := range result.Items {
		if after == nil || item.CreatedAt.After(after.CreatedAt) || (item.CreatedAt.Equal(after.CreatedAt) && item.ID > after.ID) {
			items = append(items, item)
		}
	}
	result.NextCursor = nil
	if len(items) > limit {
		last := items[limit-1]
		data, _ := json.Marshal(queueCursor{1, status, last.CreatedAt, last.ID})
		next := base64.RawURLEncoding.EncodeToString(data)
		result.NextCursor = &next
		items = items[:limit]
	}
	result.Items = items
	return result, nil
}
func (c *CatalogClient) Resolve(ctx context.Context, a *domain.Audit) (*domain.Result, error) {
	var response struct {
		domain.CatalogResult
		Action string `json:"action"`
	}
	err := c.Call(ctx, "GET", "/internal/catalog/decision-operations/"+a.OperationID.String(), nil, &response)
	if err != nil {
		var remote *domain.RemoteError
		if !errors.As(err, &remote) || remote.Status != 404 || (remote.Code != "OPERATION_NOT_FOUND" && remote.Code != "NOT_FOUND") {
			return nil, errors.New("catalog operation lookup unavailable")
		}
		var decision domain.Decision
		if err := json.Unmarshal(a.Request, &decision); err != nil {
			return nil, err
		}
		payload := struct {
			OperationID  uuid.UUID `json:"operation_id"`
			ModeratorID  uuid.UUID `json:"moderator_id"`
			Action       string    `json:"action"`
			CategoryID   *int64    `json:"resolved_category_id,omitempty"`
			CategoryName string    `json:"resolved_category_name,omitempty"`
			Reason       string    `json:"rejection_reason,omitempty"`
		}{a.OperationID, a.ModeratorID, decision.Action, decision.CategoryID, decision.CategoryName, decision.Reason}
		if err := c.Call(ctx, "POST", "/internal/catalog/submissions/"+strconv.FormatInt(a.SubmissionID, 10)+"/decision", payload, &response); err != nil {
			var remote *domain.RemoteError
			if errors.As(err, &remote) {
				codes := map[string]string{"NOT_FOUND": "SUBMISSION_NOT_FOUND", "CONFLICT": "DECISION_CONFLICT", "VALIDATION_ERROR": "INVALID_REQUEST"}
				if code, ok := codes[remote.Code]; ok {
					return nil, &domain.RemoteError{Status: remote.Status, APIError: domain.APIError{Code: code, Message: remote.Message}}
				}
			}
			return nil, err
		}
	}
	if response.Action == "approve" {
		response.Status = "approved"
	} else if response.Action == "reject" {
		response.Status = "rejected"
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
	if want == "approved" && (response.ObjectID == nil || *response.ObjectID <= 0 || response.CategoryID == nil || *response.CategoryID <= 0) {
		return nil, errors.New("invalid approval result")
	}
	if want == "rejected" && (response.ObjectID != nil || response.CategoryID != nil) {
		return nil, errors.New("invalid rejection result")
	}
	return &response.Result, nil
}

func (c *CatalogClient) pendingSubmissions(ctx context.Context) (*domain.Queue, error) {
	var result domain.Queue
	if err := c.Call(ctx, "GET", "/internal/catalog/submissions", nil, &result); err != nil {
		return nil, err
	}
	if result.Items == nil {
		return nil, errors.New("invalid catalog queue")
	}
	for _, item := range result.Items {
		if item.ID <= 0 || item.ID > 2147483647 || item.Title == "" || item.Status != "pending" || item.CreatedAt.IsZero() {
			return nil, errors.New("invalid catalog submission")
		}
	}
	return &result, nil
}

func (c *CatalogClient) GetSubmission(ctx context.Context, id int64) (*domain.Submission, error) {
	queue, err := c.pendingSubmissions(ctx)
	if err != nil {
		return nil, err
	}
	for _, item := range queue.Items {
		if item.ID == id {
			return &item, nil
		}
	}
	return nil, domain.ErrSubmissionNotFound
}
