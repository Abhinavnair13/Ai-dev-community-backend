package dbmodels

import (
	"time"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

// Community maps to the communities table.
type Community struct {
	ID          uuid.UUID `db:"id"`
	Name        string    `db:"name"`
	Description *string   `db:"description"`
	CreatedAt   time.Time `db:"created_at"`
}

// CommunityTag maps to the community_tags table.
// Embedding is computed once at creation and never recomputed per post.
type CommunityTag struct {
	ID          uuid.UUID       `db:"id"`
	CommunityID uuid.UUID       `db:"community_id"`
	Name        string          `db:"name"`
	Description string          `db:"description"`
	Embedding   pgvector.Vector `db:"embedding"`
}

// CommunityMembership maps to the community_memberships table.
type CommunityMembership struct {
	UserID      uuid.UUID `db:"user_id"`
	CommunityID uuid.UUID `db:"community_id"`
	Role        string    `db:"role"`
	JoinedAt    time.Time `db:"joined_at"`
}
