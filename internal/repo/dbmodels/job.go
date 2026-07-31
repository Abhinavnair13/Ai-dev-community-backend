package dbmodels

import (
	"time"

	"github.com/google/uuid"
)

// JobStatus represents the lifecycle state of an async job.
type JobStatus string

const (
	JobStatusPending    JobStatus = "pending"
	JobStatusProcessing JobStatus = "processing"
	JobStatusDone       JobStatus = "done"
	JobStatusFailed     JobStatus = "failed"
)

// Job maps to the jobs table (outbox pattern).
// ID is a UUIDv7 generated in application code (never by the database).
type Job struct {
	ID        uuid.UUID `db:"id"`
	JobType   string    `db:"job_type"`
	PostID    uuid.UUID `db:"post_id"`
	Status    JobStatus `db:"status"`
	Attempts  int       `db:"attempts"`
	CreatedAt time.Time `db:"created_at"`
}

const JobTypeClassifyPost = "classify_post"
