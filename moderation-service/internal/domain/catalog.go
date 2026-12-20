package domain

import (
	"time"

	"github.com/google/uuid"
)

type CatalogResult struct {
	OperationID  uuid.UUID `json:"operation_id"`
	SubmissionID int64     `json:"submission_id"`
	Result
}

type Submission struct {
	ID           int64     `json:"id"`
	Title        string    `json:"title"`
	Description  *string   `json:"description"`
	CategoryID   *int64    `json:"category_id"`
	CategoryName *string   `json:"proposed_category_name"`
	ImageURL     *string   `json:"image_url"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"created_at"`
}

type Queue struct {
	Items      []Submission `json:"items"`
	NextCursor *string      `json:"next_cursor"`
}
