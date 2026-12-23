package domain

import (
	"errors"
)

var ErrConflict = errors.New("incompatible decision")
var ErrSubmissionNotFound = errors.New("pending submission not found")

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type RemoteError struct {
	Status int
	APIError
}

func (e *RemoteError) Error() string { return e.Code }
