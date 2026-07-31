package dbmodels

import (
	"time"

	"github.com/google/uuid"
)

// Notification maps to the notifications table.
type Notification struct {
	ID        uuid.UUID  `db:"id"`
	UserID    uuid.UUID  `db:"user_id"`
	PostID    *uuid.UUID `db:"post_id"`
	Message   string     `db:"message"`
	ReadAt    *time.Time `db:"read_at"`
	CreatedAt time.Time  `db:"created_at"`
}
