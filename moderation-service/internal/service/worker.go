package service

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/alina965/moderation-service/internal/domain"
	"github.com/google/uuid"
)

func (s *Service) process(ctx context.Context, a *domain.Audit) {
	result, err := s.catalog.Resolve(ctx, a)
	storageCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err == nil {
		if s.repository.Finish(storageCtx, a, "completed", 200, result) != nil {
			log.Printf("audit update failed operation_id=%s", a.OperationID)
		}
		return
	}
	var remote *domain.RemoteError
	if errors.As(err, &remote) {
		allowed := map[string]int{"INVALID_REQUEST": 400, "INVALID_CATEGORY": 400, "SUBMISSION_NOT_FOUND": 404, "DECISION_CONFLICT": 409, "ALREADY_REVIEWED": 409}
		if status, ok := allowed[remote.Code]; ok && status == remote.Status {
			if s.repository.Finish(storageCtx, a, "failed", status, domain.APIError{Code: remote.Code, Message: "Catalog отклонил операцию: " + remote.Code}) != nil {
				log.Printf("audit update failed operation_id=%s", a.OperationID)
			}
			return
		}
	}
	if s.repository.Retry(storageCtx, a) != nil {
		log.Printf("retry scheduling failed operation_id=%s", a.OperationID)
	}
}

func (s *Service) RunWorker(ctx context.Context) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		if ctx.Err() != nil {
			return
		}
		a, err := s.repository.Claim(ctx, uuid.Nil)
		if err == nil && a != nil {
			s.process(ctx, a)
			continue
		}
		if err != nil && ctx.Err() == nil {
			log.Print("moderation worker: database unavailable")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
