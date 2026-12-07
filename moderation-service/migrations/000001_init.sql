BEGIN;
CREATE TABLE IF NOT EXISTS catalog_review_audit (
    operation_id UUID PRIMARY KEY,
    submission_id UUID NOT NULL,
    moderator_id UUID NOT NULL,
    request JSONB NOT NULL,
    payload_hash TEXT NOT NULL,
    state TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'completed', 'failed')),
    result JSONB,
    response_status INTEGER,
    attempts INTEGER NOT NULL DEFAULT 0,
    lease_until TIMESTAMPTZ,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK ((state = 'pending' AND result IS NULL AND response_status IS NULL)
        OR (state = 'completed' AND result IS NOT NULL AND response_status = 200)
        OR (state = 'failed' AND result IS NOT NULL AND response_status IN (400,404,409)))
);
CREATE UNIQUE INDEX IF NOT EXISTS catalog_review_active_submission_unique
    ON catalog_review_audit(submission_id) WHERE state <> 'failed';
CREATE INDEX IF NOT EXISTS catalog_review_retry_idx
    ON catalog_review_audit(next_attempt_at, created_at) WHERE state = 'pending';
CREATE INDEX IF NOT EXISTS catalog_review_submission_idx
    ON catalog_review_audit(submission_id, created_at DESC);
COMMIT;
