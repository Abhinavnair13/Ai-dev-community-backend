package services

import (
	"context"

	"go.uber.org/zap"

	apierror "developer-community/backend/common/error"
	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/repo/dbmodels"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

// SearchService handles semantic search and related-posts lookup.
type SearchService struct {
	logger   *zap.SugaredLogger
	postRepo *repo.PostRepo
	ai       AIClient
}

// NewSearchService creates a SearchService.
func NewSearchService(postRepo *repo.PostRepo, ai AIClient, logger *zap.SugaredLogger) *SearchService {
	return &SearchService{logger: logger, postRepo: postRepo, ai: ai}
}

// SemanticSearch embeds the query text and returns the nearest published posts.
func (s *SearchService) SemanticSearch(ctx context.Context, query string, limit int) ([]*dbmodels.Post, error) {
	s.logger.Debugf("Executing SemanticSearch")
	vec, err := s.ai.Embed(ctx, query)
	if err != nil {
		return nil, apierror.Internal("failed to embed search query")
	}
	posts, err := s.postRepo.SemanticSearch(ctx, pgvector.NewVector(vec), limit)
	if err != nil {
		return nil, apierror.Internal("failed to search posts")
	}
	return posts, nil
}

// RelatedPosts returns posts nearest by embedding to the given post.
func (s *SearchService) RelatedPosts(ctx context.Context, postID uuid.UUID, limit int) ([]*dbmodels.Post, error) {
	s.logger.Debugf("Executing RelatedPosts")
	post, err := s.postRepo.GetByID(ctx, postID)
	if err != nil {
		return nil, err // sql.ErrNoRows → 404 in controller
	}
	if post.Embedding == nil {
		return []*dbmodels.Post{}, nil // post not yet classified
	}

	related, err := s.postRepo.RelatedPosts(ctx, postID, *post.Embedding, limit)
	if err != nil {
		return nil, apierror.Internal("failed to fetch related posts")
	}
	return related, nil
}
