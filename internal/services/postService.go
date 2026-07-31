package services

import (
	"context"
	"time"

	apierror "developer-community/backend/common/error"
	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/repo/dbmodels"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"go.uber.org/zap"
)

// PostService handles post creation, deletion, and discovery.
type PostService struct {
	postRepo      *repo.PostRepo
	communityRepo *repo.CommunityRepo
	jobRepo       *repo.JobRepo
	db            *sqlx.DB
	logger        *zap.SugaredLogger
}

// NewPostService creates a PostService.
func NewPostService(
	postRepo *repo.PostRepo,
	communityRepo *repo.CommunityRepo,
	jobRepo *repo.JobRepo,
	db *sqlx.DB,
	logger *zap.SugaredLogger,
) *PostService {
	return &PostService{
		postRepo:      postRepo,
		communityRepo: communityRepo,
		jobRepo:       jobRepo,
		db:            db,
		logger:        logger,
	}
}

// CreateResult holds the newly created post returned from CreatePost.
type CreateResult struct {
	Post *dbmodels.Post
}

// CreatePost inserts a post and its classification job in a single transaction
// (outbox pattern). Returns 202 Accepted — classification is async.
//
// UUIDv7 is generated here in the service layer so the same ID can be
// attached to the outbox job row without a DB lookup.
func (s *PostService) CreatePost(ctx context.Context, communityID, userID uuid.UUID, title, body string) (*CreateResult, error) {
	// Verify community exists
	if _, err := s.communityRepo.GetByID(ctx, communityID); err != nil {
		return nil, apierror.NotFound("community not found")
	}

	// Generate UUIDv7 in application code — never rely on DB default
	postID, err := uuid.NewV7()
	if err != nil {
		return nil, apierror.Internal("failed to generate post ID")
	}
	jobID, err := uuid.NewV7()
	if err != nil {
		return nil, apierror.Internal("failed to generate job ID")
	}

	now := time.Now().UTC()

	post := &dbmodels.Post{
		ID:          postID,
		CommunityID: communityID,
		UserID:      userID,
		Title:       title,
		Body:        body,
		Status:      dbmodels.PostStatusPending,
		CreatedAt:   now,
	}

	job := &dbmodels.Job{
		ID:        jobID,
		JobType:   dbmodels.JobTypeClassifyPost,
		PostID:    postID,
		Status:    dbmodels.JobStatusPending,
		Attempts:  0,
		CreatedAt: now,
	}

	// One transaction — no dual-write gap
	tx, err := s.db.BeginTxx(ctx, nil)
	if err != nil {
		return nil, apierror.Internal("failed to begin transaction")
	}
	defer tx.Rollback() //nolint:errcheck

	if err := s.postRepo.InsertTx(ctx, tx, post); err != nil {
		return nil, apierror.Internal("failed to create post")
	}
	if err := s.jobRepo.InsertTx(ctx, tx, job); err != nil {
		return nil, apierror.Internal("failed to create classification job")
	}

	if err := tx.Commit(); err != nil {
		return nil, apierror.Internal("failed to commit post creation")
	}

	return &CreateResult{Post: post}, nil
}

// DeletePost deletes a post by ID, enforcing author ownership.
func (s *PostService) DeletePost(ctx context.Context, id, userID uuid.UUID) error {
	s.logger.Debugf("Executing DeletePost")
	err := s.postRepo.Delete(ctx, id, userID)
	if err != nil {
		if repo.IsNotOwner(err) {
			return apierror.NotFound("post not found or you are not the author")
		}
		return apierror.Internal("failed to delete post")
	}
	return nil
}

// GetUserPosts returns all posts authored by the given user.
func (s *PostService) GetUserPosts(ctx context.Context, userID uuid.UUID) ([]*dbmodels.Post, error) {
	s.logger.Debugf("Executing GetUserPosts")
	posts, err := s.postRepo.GetPostsByUser(ctx, userID)
	if err != nil {
		return nil, apierror.Internal("failed to fetch user posts")
	}
	return posts, nil
}

// GetPost returns a post by ID.
func (s *PostService) GetPost(ctx context.Context, postID uuid.UUID) (*dbmodels.Post, error) {
	post, err := s.postRepo.GetByID(ctx, postID)
	if err != nil {
		return nil, err // let the caller handle sql.ErrNoRows → 404
	}
	return post, nil
}
