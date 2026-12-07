package domain

import (
	"github.com/google/uuid"
)

type Audit struct {
	OperationID    uuid.UUID
	SubmissionID   uuid.UUID
	ModeratorID    uuid.UUID
	Request        []byte
	Hash           string
	State          string
	Result         []byte
	ResponseStatus *int
	Attempts       int
}
