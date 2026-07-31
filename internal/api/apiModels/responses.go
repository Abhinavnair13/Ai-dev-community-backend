package apiModels

import (
	"time"

	"developer-community/backend/internal/repo/dbmodels"

	"github.com/google/uuid"
)

// --- Auth ---

type AuthResponse struct {
	Token    string    `json:"token"`
	UserID   uuid.UUID `json:"user_id"`
	Username string    `json:"username"`
	Email    string    `json:"email"`
}

// --- Communities ---

type CommunityResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	IsJoined    bool      `json:"is_joined"`
}

func CommunityFromDB(c *dbmodels.Community, isJoined bool) *CommunityResponse {
	return &CommunityResponse{
		ID:          c.ID,
		Name:        c.Name,
		Description: c.Description,
		CreatedAt:   c.CreatedAt,
		IsJoined:    isJoined,
	}
}

// --- Posts ---

type PostResponse struct {
	ID              uuid.UUID `json:"id"`
	CommunityID     uuid.UUID `json:"community_id"`
	UserID          uuid.UUID `json:"user_id"`
	Title           string    `json:"title"`
	Body            string    `json:"body"`
	Status                       string    `json:"status"`
	Tag                          *string   `json:"tag,omitempty"`
	RejectionReason              *string   `json:"rejection_reason,omitempty"`
	HumanReadableRejectionReason *string   `json:"human_readable_rejection_reason,omitempty"`
	CreatedAt                    time.Time `json:"created_at"`
}

func PostFromDB(p *dbmodels.Post) *PostResponse {
	return &PostResponse{
		ID:                           p.ID,
		CommunityID:                  p.CommunityID,
		UserID:                       p.UserID,
		Title:                        p.Title,
		Body:                         p.Body,
		Status:                       string(p.Status),
		Tag:                          p.Tag,
		RejectionReason:              p.RejectionReason,
		HumanReadableRejectionReason: p.HumanReadableRejectionReason,
		CreatedAt:                    p.CreatedAt,
	}
}

// --- Feed ---

type FeedResponse struct {
	Posts      []*PostResponse `json:"posts"`
	NextCursor string          `json:"next_cursor,omitempty"`
}

// --- Notifications ---

type NotificationResponse struct {
	ID        uuid.UUID  `json:"id"`
	UserID    uuid.UUID  `json:"user_id"`
	PostID    *uuid.UUID `json:"post_id,omitempty"`
	Message   string     `json:"message"`
	ReadAt    *time.Time `json:"read_at,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
}

func NotificationFromDB(n *dbmodels.Notification) *NotificationResponse {
	return &NotificationResponse{
		ID:        n.ID,
		UserID:    n.UserID,
		PostID:    n.PostID,
		Message:   n.Message,
		ReadAt:    n.ReadAt,
		CreatedAt: n.CreatedAt,
	}
}
