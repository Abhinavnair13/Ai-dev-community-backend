package dbmodels

import (
	"time"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

// PostStatus represents the lifecycle state of a post.
type PostStatus string

const (
	PostStatusPending   PostStatus = "pending"
	PostStatusPublished PostStatus = "published"
	PostStatusRejected  PostStatus = "rejected"
)

// Post maps to the posts table.
// ID is a UUIDv7 generated in application code (never by the database).
type Post struct {
	ID              uuid.UUID        `db:"id"`
	CommunityID     uuid.UUID        `db:"community_id"`
	UserID          uuid.UUID        `db:"user_id"`
	Title           string           `db:"title"`
	Body            string           `db:"body"`
	Status          PostStatus       `db:"status"`
	Tag             *string          `db:"tag"`
	RejectionReason              *string          `db:"rejection_reason"`
	HumanReadableRejectionReason *string          `db:"human_readable_rejection_reason"`
	Embedding                    *pgvector.Vector `db:"embedding"`
	CreatedAt                    time.Time        `db:"created_at"`
}
