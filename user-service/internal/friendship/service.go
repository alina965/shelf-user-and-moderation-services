package friendship

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	domain2 "github.com/alina965/user-service/internal/domain"
	"github.com/google/uuid"
)

type Repository interface {
	Send(context.Context, uuid.UUID, uuid.UUID, string) (*domain2.FriendRequest, error)
	Resolve(context.Context, uuid.UUID, uuid.UUID, bool) error
	Remove(context.Context, uuid.UUID, uuid.UUID) error
	Requests(context.Context, uuid.UUID, string, int, *domain2.FriendRequestsCursor) ([]domain2.FriendRequestItem, error)
	Friends(context.Context, uuid.UUID, uuid.UUID, int, *domain2.FriendsCursor) ([]domain2.FriendRow, error)
	SetBlock(context.Context, uuid.UUID, uuid.UUID, bool) error
	Blocks(context.Context, uuid.UUID, int, *domain2.BlocksCursor) ([]domain2.FriendRow, error)
}

type Service struct {
	repository Repository
}

func NewService(repository Repository) *Service {
	return &Service{repository: repository}
}

func storageError(err error) error {
	if err == nil {
		return nil
	}
	var conflict *domain2.RequestConflict
	if errors.As(err, &conflict) {
		return err
	}
	for _, expected := range []error{domain2.ErrSelfFriendship, domain2.ErrIdempotencyConflict, domain2.ErrProfileNotFound, domain2.ErrRequestNotFound, domain2.ErrRequestRecipient,
		domain2.ErrRequestState, domain2.ErrInteractionBlocked, domain2.ErrAlreadyFriends, domain2.ErrFriendsHidden} {
		if errors.Is(err, expected) {
			return err
		}
	}
	return fmt.Errorf("%w: %w", domain2.ErrAccessCheckUnavailable, err)
}

var idempotencyKeyPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)

func (s *Service) Send(ctx context.Context, sender, recipient uuid.UUID, key string) (*domain2.FriendRequest, error) {
	if key == "" {
		return nil, domain2.ErrIdempotencyKeyRequired
	}
	if !idempotencyKeyPattern.MatchString(key) {
		return nil, domain2.ErrInvalidIdempotencyKey
	}
	request, err := s.repository.Send(ctx, sender, recipient, key)
	return request, storageError(err)
}

func (s *Service) Resolve(ctx context.Context, actor, requestID uuid.UUID, accept bool) error {
	return storageError(s.repository.Resolve(ctx, actor, requestID, accept))
}

func (s *Service) Remove(ctx context.Context, actor, friend uuid.UUID) error {
	if actor == friend {
		return domain2.ErrSelfFriendship
	}
	return storageError(s.repository.Remove(ctx, actor, friend))
}

func (s *Service) SetBlock(ctx context.Context, actor, target uuid.UUID, enabled bool) error {
	if actor == target {
		return domain2.ErrSelfFriendship
	}
	return storageError(s.repository.SetBlock(ctx, actor, target, enabled))
}

func (s *Service) Blocks(ctx context.Context, userID uuid.UUID, limit int, cursor string) (*domain2.UserSearchResponse, error) {
	if limit < 1 || limit > 20 {
		return nil, domain2.ErrInvalidLimit
	}
	var after *domain2.BlocksCursor
	if cursor != "" {
		after = &domain2.BlocksCursor{}
		if err := decodeCursor(cursor, after); err != nil {
			return nil, err
		}
		if after.Version != 1 || after.UserID != userID || after.Name == "" || after.ID == uuid.Nil {
			return nil, domain2.ErrInvalidCursor
		}
	}
	rows, err := s.repository.Blocks(ctx, userID, limit+1, after)
	if err != nil {
		return nil, storageError(err)
	}
	response := &domain2.UserSearchResponse{Items: make([]domain2.UserPreview, 0)}
	if len(rows) > limit {
		last := rows[limit-1]
		response.NextCursor, err = encodeCursor(domain2.BlocksCursor{Version: 1, UserID: userID, Name: last.SortName, ID: last.ID})
		if err != nil {
			return nil, err
		}
		rows = rows[:limit]
	}
	for _, row := range rows {
		response.Items = append(response.Items, row.UserPreview)
	}
	return response, nil
}

func decodeCursor(cursor string, value any) error {
	if len(cursor) > 4096 {
		return domain2.ErrInvalidCursor
	}
	data, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return domain2.ErrInvalidCursor
	}
	if err := json.Unmarshal(data, value); err != nil {
		return domain2.ErrInvalidCursor
	}
	return nil
}

func encodeCursor(value any) (*string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	cursor := base64.RawURLEncoding.EncodeToString(data)
	return &cursor, nil
}

func (s *Service) Requests(ctx context.Context, userID uuid.UUID, direction string, limit int, cursor string) (*domain2.FriendRequestsResponse, error) {
	if direction != "incoming" && direction != "outgoing" {
		return nil, domain2.ErrInvalidDirection
	}
	if limit < 1 || limit > 20 {
		return nil, domain2.ErrInvalidLimit
	}
	var after *domain2.FriendRequestsCursor
	if cursor != "" {
		after = &domain2.FriendRequestsCursor{}
		if err := decodeCursor(cursor, after); err != nil {
			return nil, err
		}
		if after.Version != 1 || after.UserID != userID || after.Direction != direction || after.ID == uuid.Nil || after.CreatedAt.IsZero() {
			return nil, domain2.ErrInvalidCursor
		}
	}
	items, err := s.repository.Requests(ctx, userID, direction, limit+1, after)
	if err != nil {
		return nil, storageError(err)
	}
	response := &domain2.FriendRequestsResponse{Items: items}
	if len(items) > limit {
		last := items[limit-1]
		response.NextCursor, err = encodeCursor(domain2.FriendRequestsCursor{Version: 1, UserID: userID, Direction: direction, CreatedAt: last.CreatedAt, ID: last.ID})
		if err != nil {
			return nil, err
		}
		response.Items = items[:limit]
	}
	return response, nil
}

func (s *Service) Friends(ctx context.Context, owner, viewer uuid.UUID, limit int, cursor string) (*domain2.UserSearchResponse, error) {
	if limit < 1 || limit > 20 {
		return nil, domain2.ErrInvalidLimit
	}
	var after *domain2.FriendsCursor
	if cursor != "" {
		after = &domain2.FriendsCursor{}
		if err := decodeCursor(cursor, after); err != nil {
			return nil, err
		}
		if after.Version != 1 || after.OwnerID != owner || after.ViewerID != viewer || after.ID == uuid.Nil || after.Name == "" {
			return nil, domain2.ErrInvalidCursor
		}
	}
	rows, err := s.repository.Friends(ctx, owner, viewer, limit+1, after)
	if err != nil {
		return nil, storageError(err)
	}
	response := &domain2.UserSearchResponse{Items: make([]domain2.UserPreview, 0)}
	if len(rows) > limit {
		last := rows[limit-1]
		response.NextCursor, err = encodeCursor(domain2.FriendsCursor{Version: 1, OwnerID: owner, ViewerID: viewer, Name: last.SortName, ID: last.ID})
		if err != nil {
			return nil, err
		}
		rows = rows[:limit]
	}
	for _, row := range rows {
		response.Items = append(response.Items, row.UserPreview)
	}
	return response, nil
}
