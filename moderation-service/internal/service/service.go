package service

import (
	"context"

	"github.com/alina965/moderation-service/internal/domain"
	"github.com/google/uuid"
)

type AuditRepository interface {
	Begin(context.Context, int64, uuid.UUID, domain.Decision) (*domain.Audit, error)
	Get(context.Context, uuid.UUID) (*domain.Audit, error)
	Claim(context.Context, uuid.UUID) (*domain.Audit, error)
	Finish(context.Context, *domain.Audit, string, int, any) error
	Retry(context.Context, *domain.Audit) error
}

type CatalogClient interface {
	GetSubmission(context.Context, int64) (*domain.Submission, error)
	Queue(context.Context, string, int, string) (*domain.Queue, error)
	Resolve(context.Context, *domain.Audit) (*domain.Result, error)
}

type Service struct {
	repository AuditRepository
	catalog    CatalogClient
}

func NewService(repository AuditRepository, catalog CatalogClient) *Service {
	return &Service{repository: repository, catalog: catalog}
}

func (s *Service) Queue(ctx context.Context, status string, limit int, cursor string) (*domain.Queue, error) {
	return s.catalog.Queue(ctx, status, limit, cursor)
}

func (s *Service) GetSubmission(ctx context.Context, id int64) (*domain.Submission, error) {
	return s.catalog.GetSubmission(ctx, id)
}

func (s *Service) Decide(ctx context.Context, submission int64, moderator uuid.UUID, decision domain.Decision) (*domain.Audit, error) {
	audit, err := s.repository.Begin(ctx, submission, moderator, decision)
	if err != nil {
		return nil, err
	}
	if audit.State == "pending" {
		claimed, err := s.repository.Claim(ctx, audit.OperationID)
		if err != nil {
			return nil, err
		}
		if claimed != nil {
			s.process(ctx, claimed)
		}
		audit, err = s.repository.Get(ctx, audit.OperationID)
		if err != nil {
			return nil, err
		}
	}
	return audit, nil
}
