package domain

import (
	"errors"
)

var ErrConflict = errors.New("incompatible decision")

type APIError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type RemoteError struct {
	Status int
	APIError
}

func (e *RemoteError) Error() string { return e.Code }
