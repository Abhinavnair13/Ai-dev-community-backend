package repo

import (
	"context"
	"time"

	"go.uber.org/zap"

	"developer-community/backend/internal/repo/dbmodels"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/pgvector/pgvector-go"
)

// PostRepo handles all database operations for posts.
type PostRepo struct {
	logger *zap.SugaredLogger
	db     *sqlx.DB
}

// NewPostRepo creates a PostRepo backed by the given sqlx.DB.
func NewPostRepo(db *sqlx.DB, logger *zap.SugaredLogger) *PostRepo {
	return &PostRepo{logger: logger, db: db}
}

// Insert persists a new post. The ID must be pre-generated (UUIDv7) by the
// caller — this method never generates or fetches one via RETURNING.
func (r *PostRepo) Insert(ctx context.Context, p *dbmodels.Post) error {
	r.logger.Debugf("Executing Insert")
	const q = `
		INSERT INTO posts (id, community_id, user_id, title, body, status, created_at)
		VALUES (:id, :community_id, :user_id, :title, :body, :status, :created_at)`
	_, err := r.db.NamedExecContext(ctx, q, p)
	return err
}

// InsertTx persists a new post within an existing transaction.
func (r *PostRepo) InsertTx(ctx context.Context, tx *sqlx.Tx, p *dbmodels.Post) error {
	r.logger.Debugf("Executing InsertTx")
	const q = `
		INSERT INTO posts (id, community_id, user_id, title, body, status, created_at)
		VALUES (:id, :community_id, :user_id, :title, :body, :status, :created_at)`
	_, err := tx.NamedExecContext(ctx, q, p)
	return err
}

// GetByID fetches a single post by ID.
func (r *PostRepo) GetByID(ctx context.Context, id uuid.UUID) (*dbmodels.Post, error) {
	r.logger.Debugf("Executing GetByID")
	var post dbmodels.Post
	err := r.db.GetContext(ctx, &post, `SELECT * FROM posts WHERE id = $1`, id)
	if err != nil {
		return nil, err
	}
	return &post, nil
}

// UpdateStatusPublished sets status=published, tag, and embedding.
func (r *PostRepo) UpdateStatusPublished(ctx context.Context, id uuid.UUID, tag string, embedding pgvector.Vector) error {
	r.logger.Debugf("Executing UpdateStatusPublished")
	const q = `
		UPDATE posts SET status = 'published', tag = $2, embedding = $3
		WHERE id = $1`
	_, err := r.db.ExecContext(ctx, q, id, tag, embedding)
	return err
}

// UpdateStatusRejected sets status=rejected and rejection_reason.
func (r *PostRepo) UpdateStatusRejected(ctx context.Context, id uuid.UUID, reason string, humanReadableReason string) error {
	r.logger.Debugf("Executing UpdateStatusRejected")
	const q = `UPDATE posts SET status = 'rejected', rejection_reason = $2, human_readable_rejection_reason = $3 WHERE id = $1`
	_, err := r.db.ExecContext(ctx, q, id, reason, humanReadableReason)
	return err
}

// Delete removes a post by ID, enforcing author ownership.
func (r *PostRepo) Delete(ctx context.Context, id, userID uuid.UUID) error {
	r.logger.Debugf("Executing Delete")
	const q = `DELETE FROM posts WHERE id = $1 AND user_id = $2`
	res, err := r.db.ExecContext(ctx, q, id, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return errNotOwner
	}
	return nil
}

// FeedPage returns published posts for a community, cursor-paginated on
// (created_at, id). Pass zero values for the cursor to get the first page.
func (r *PostRepo) FeedPage(ctx context.Context, communityID uuid.UUID, cursorTime time.Time, cursorID uuid.UUID, limit int) ([]*dbmodels.Post, error) {
	r.logger.Debugf("Executing FeedPage")
	var posts []*dbmodels.Post
	const q = `
		SELECT id, community_id, user_id, title, body, status, tag, rejection_reason, human_readable_rejection_reason, created_at
		FROM posts
		WHERE community_id = $1
		  AND status = 'published'
		  AND (created_at, id) < ($2, $3)
		ORDER BY created_at DESC, id DESC
		LIMIT $4`
	err := r.db.SelectContext(ctx, &posts, q, communityID, cursorTime, cursorID, limit)
	return posts, err
}

// FeedPageFirst returns the first page (no cursor) of published posts.
func (r *PostRepo) FeedPageFirst(ctx context.Context, communityID uuid.UUID, limit int) ([]*dbmodels.Post, error) {
	r.logger.Debugf("Executing FeedPageFirst")
	var posts []*dbmodels.Post
	const q = `
		SELECT id, community_id, user_id, title, body, status, tag, rejection_reason, human_readable_rejection_reason, created_at
		FROM posts
		WHERE community_id = $1 AND status = 'published'
		ORDER BY created_at DESC, id DESC
		LIMIT $2`
	err := r.db.SelectContext(ctx, &posts, q, communityID, limit)
	return posts, err
}

// SemanticSearch returns at most `limit` published posts ordered by cosine
// distance to the given query embedding. No ivfflat/hnsw index — sequential
// scan is intentional at this scale (see database-rules.mdc).
func (r *PostRepo) SemanticSearch(ctx context.Context, queryEmbedding pgvector.Vector, limit int) ([]*dbmodels.Post, error) {
	r.logger.Debugf("Executing SemanticSearch")
	var posts []*dbmodels.Post
	const q = `
		SELECT id, community_id, user_id, title, body, status, tag, created_at
		FROM posts
		WHERE status = 'published' AND embedding IS NOT NULL
		ORDER BY embedding <=> $1
		LIMIT $2`
	err := r.db.SelectContext(ctx, &posts, q, queryEmbedding, limit)
	return posts, err
}

// RelatedPosts returns `limit` published posts nearest to the given post's
// embedding, excluding the post itself.
func (r *PostRepo) RelatedPosts(ctx context.Context, postID uuid.UUID, queryEmbedding pgvector.Vector, limit int) ([]*dbmodels.Post, error) {
	r.logger.Debugf("Executing RelatedPosts")
	var posts []*dbmodels.Post
	const q = `
		SELECT id, community_id, user_id, title, body, status, tag, created_at
		FROM posts
		WHERE status = 'published'
		  AND embedding IS NOT NULL
		  AND id != $2
		ORDER BY embedding <=> $1
		LIMIT $3`
	err := r.db.SelectContext(ctx, &posts, q, queryEmbedding, postID, limit)
	return posts, err
}

// sentinel for delete ownership check
var errNotOwner = &ownershipError{}

type ownershipError struct{}

func (e *ownershipError) Error() string { return "post not found or not owned by user" }

// IsNotOwner checks whether the given error is an ownership / not-found error from Delete.
func IsNotOwner(err error) bool {
	_, ok := err.(*ownershipError)
	return ok
}

// GetPostsByUser returns all posts created by a given user, ordered by creation time descending.
func (r *PostRepo) GetPostsByUser(ctx context.Context, userID uuid.UUID) ([]*dbmodels.Post, error) {
	r.logger.Debugf("Executing GetPostsByUser")
	var posts []*dbmodels.Post
	const q = `
		SELECT id, community_id, user_id, title, body, status, tag, rejection_reason, human_readable_rejection_reason, created_at
		FROM posts
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC`
	err := r.db.SelectContext(ctx, &posts, q, userID)
	return posts, err
}
