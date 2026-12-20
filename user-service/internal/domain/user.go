package domain

import (
	"time"

	"github.com/google/uuid"
)

type User struct {
	Role         string    `json:"role"`
	ID           uuid.UUID `json:"id"`
	Email        string    `json:"email"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
}
