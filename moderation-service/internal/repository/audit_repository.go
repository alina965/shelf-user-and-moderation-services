package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/alina965/moderation-service/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AuditRepository struct{ db *pgxpool.Pool }

func NewAuditRepository(db *pgxpool.Pool) *AuditRepository { return &AuditRepository{db: db} }

const auditColumns = `operation_id,submission_id,moderator_id,request,payload_hash,state,result,response_status,attempts`

func scanAudit(row pgx.Row) (*domain.Audit, error) {
	a := &domain.Audit{}
	err := row.Scan(&a.OperationID, &a.SubmissionID, &a.ModeratorID, &a.Request, &a.Hash, &a.State, &a.Result, &a.ResponseStatus, &a.Attempts)
	return a, err
}

func (s *AuditRepository) Begin(ctx context.Context, submission int64, moderator uuid.UUID, decision domain.Decision) (*domain.Audit, error) {
	request, err := json.Marshal(decision)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(request)
	hash := hex.EncodeToString(sum[:])
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, strconv.FormatInt(submission, 10)); err != nil {
		return nil, err
	}
	a, err := scanAudit(tx.QueryRow(ctx, `SELECT `+auditColumns+` FROM catalog_review_audit
		WHERE submission_id=$1 AND (state <> 'failed' OR payload_hash=$2)
		ORDER BY (state <> 'failed') DESC,created_at DESC LIMIT 1 FOR UPDATE`, submission, hash))
	if errors.Is(err, pgx.ErrNoRows) {
		a, err = scanAudit(tx.QueryRow(ctx, `INSERT INTO catalog_review_audit
			(operation_id,submission_id,moderator_id,request,payload_hash) VALUES ($1,$2,$3,$4,$5)
			RETURNING `+auditColumns, uuid.New(), submission, moderator, request, hash))
	}
	if err != nil {
		return nil, err
	}
	if a.Hash != hash {
		return nil, domain.ErrConflict
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return a, nil
}

func (s *AuditRepository) Get(ctx context.Context, id uuid.UUID) (*domain.Audit, error) {
	return scanAudit(s.db.QueryRow(ctx, `SELECT `+auditColumns+` FROM catalog_review_audit WHERE operation_id=$1`, id))
}

func (s *AuditRepository) Claim(ctx context.Context, id uuid.UUID) (*domain.Audit, error) {
	a, err := scanAudit(s.db.QueryRow(ctx, `UPDATE catalog_review_audit SET lease_until=now()+interval '45 seconds',
		attempts=attempts+1,updated_at=now() WHERE operation_id=(SELECT operation_id FROM catalog_review_audit
		WHERE state='pending' AND (lease_until IS NULL OR lease_until < now()) AND next_attempt_at <= now()
		AND ($1::uuid='00000000-0000-0000-0000-000000000000' OR operation_id=$1)
		ORDER BY next_attempt_at,created_at FOR UPDATE SKIP LOCKED LIMIT 1) RETURNING `+auditColumns, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return a, err
}

func (s *AuditRepository) Finish(ctx context.Context, a *domain.Audit, state string, status int, result any) error {
	data, err := json.Marshal(result)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(ctx, `UPDATE catalog_review_audit SET state=$2,response_status=$3,result=$4,
		lease_until=NULL,updated_at=now() WHERE operation_id=$1 AND state='pending' AND attempts=$5`,
		a.OperationID, state, status, data, a.Attempts)
	return err
}

func (s *AuditRepository) Retry(ctx context.Context, a *domain.Audit) error {
	delay := time.Duration(1<<min(a.Attempts, 8)) * time.Second
	_, err := s.db.Exec(ctx, `UPDATE catalog_review_audit SET lease_until=NULL,
		next_attempt_at=now()+$2 * interval '1 second',updated_at=now() WHERE operation_id=$1 AND state='pending' AND attempts=$3`,
		a.OperationID, int64(delay/time.Second), a.Attempts)
	return err
}
