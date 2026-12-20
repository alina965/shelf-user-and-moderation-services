BEGIN;
CREATE TABLE IF NOT EXISTS catalog_review_audit (
    operation_id UUID PRIMARY KEY,
    submission_id BIGINT NOT NULL CHECK (submission_id BETWEEN 1 AND 2147483647),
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
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='catalog_review_audit' AND column_name='submission_id' AND udt_name='uuid') THEN
  IF EXISTS (SELECT 1 FROM catalog_review_audit) THEN
   RAISE EXCEPTION 'Legacy UUID submission IDs require an explicit mapping to Catalog numeric IDs; data was not changed';
  END IF;
  ALTER TABLE catalog_review_audit ALTER COLUMN submission_id TYPE BIGINT USING NULL::bigint;
 END IF;
END $$;
CREATE UNIQUE INDEX IF NOT EXISTS catalog_review_active_submission_unique
    ON catalog_review_audit(submission_id) WHERE state <> 'failed';
CREATE INDEX IF NOT EXISTS catalog_review_retry_idx
    ON catalog_review_audit(next_attempt_at, created_at) WHERE state = 'pending';
CREATE INDEX IF NOT EXISTS catalog_review_submission_idx
    ON catalog_review_audit(submission_id, created_at DESC);
COMMIT;
