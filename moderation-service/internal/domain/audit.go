package domain

import (
	"github.com/google/uuid"
)

type Audit struct {
	OperationID    uuid.UUID
	SubmissionID   int64
	ModeratorID    uuid.UUID
	Request        []byte
	Hash           string
	State          string
	Result         []byte
	ResponseStatus *int
	Attempts       int
}
