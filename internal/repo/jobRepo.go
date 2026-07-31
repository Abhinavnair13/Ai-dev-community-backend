package repo

import (
	"context"

	"go.uber.org/zap"

	"developer-community/backend/internal/repo/dbmodels"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// JobRepo handles all database operations for async jobs.
type JobRepo struct {
	logger *zap.SugaredLogger
	db     *sqlx.DB
}

// NewJobRepo creates a JobRepo backed by the given sqlx.DB.
func NewJobRepo(db *sqlx.DB, logger *zap.SugaredLogger) *JobRepo {
	return &JobRepo{logger: logger, db: db}
}

// InsertTx inserts a job row within an existing transaction. This is used by
// the post service to insert the post + job in one atomic operation (outbox).
func (r *JobRepo) InsertTx(ctx context.Context, tx *sqlx.Tx, job *dbmodels.Job) error {
	r.logger.Debugf("Executing InsertTx")
	const q = `
		INSERT INTO jobs (id, job_type, post_id, status, attempts, created_at)
		VALUES (:id, :job_type, :post_id, :status, :attempts, :created_at)`
	_, err := tx.NamedExecContext(ctx, q, job)
	return err
}

// ClaimNextPending atomically selects up to `limit` pending jobs, marks them
// processing, and returns them. Uses FOR UPDATE SKIP LOCKED for safe concurrent
// workers.
func (r *JobRepo) ClaimNextPending(ctx context.Context, limit int) ([]*dbmodels.Job, error) {
	// r.logger.Debugf("Executing ClaimNextPending")
	var jobs []*dbmodels.Job
	// Select pending jobs and immediately mark processing in one CTE to avoid
	// a separate UPDATE round-trip.
	const q = `
		WITH claimed AS (
			SELECT id FROM jobs
			WHERE status = 'pending'
			ORDER BY created_at
			LIMIT $1
			FOR UPDATE SKIP LOCKED
		)
		UPDATE jobs SET status = 'processing'
		WHERE id IN (SELECT id FROM claimed)
		RETURNING id, job_type, post_id, status, attempts, created_at`
	err := r.db.SelectContext(ctx, &jobs, q, limit)
	return jobs, err
}

// MarkDone marks a job as done.
func (r *JobRepo) MarkDone(ctx context.Context, id uuid.UUID) error {
	r.logger.Debugf("Executing MarkDone")
	_, err := r.db.ExecContext(ctx, `UPDATE jobs SET status = 'done' WHERE id = $1`, id)
	return err
}

// MarkFailed increments attempts and returns the job to pending for retry.
// Does NOT mark as failed — on failure leave pending so the worker retries.
func (r *JobRepo) MarkFailed(ctx context.Context, id uuid.UUID) error {
	r.logger.Debugf("Executing MarkFailed")
	const q = `UPDATE jobs SET status = 'pending', attempts = attempts + 1 WHERE id = $1`
	_, err := r.db.ExecContext(ctx, q, id)
	return err
}

// MarkFailedPermanent marks a job permanently failed after max attempts.
func (r *JobRepo) MarkFailedPermanent(ctx context.Context, id uuid.UUID) error {
	r.logger.Debugf("Executing MarkFailedPermanent")
	const q = `UPDATE jobs SET status = 'failed', attempts = attempts + 1 WHERE id = $1`
	_, err := r.db.ExecContext(ctx, q, id)
	return err
}

// GetAttempts returns the current attempt count for a job.
func (r *JobRepo) GetAttempts(ctx context.Context, id uuid.UUID) (int, error) {
	r.logger.Debugf("Executing GetAttempts")
	var attempts int
	err := r.db.QueryRowxContext(ctx, `SELECT attempts FROM jobs WHERE id = $1`, id).Scan(&attempts)
	return attempts, err
}
