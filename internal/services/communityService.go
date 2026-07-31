package services

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	apierror "developer-community/backend/common/error"
	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/repo/dbmodels"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/pgvector/pgvector-go"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

const (
	feedVersionKey = "feed:community:%s:version"
	feedPageKey    = "feed:community:%s:v%d:page:%s" // page = cursor string
)

// CommunityService handles community and feed business logic.
type CommunityService struct {
	communityRepo *repo.CommunityRepo
	postRepo      *repo.PostRepo
	redis         *redis.Client
	ai            AIClient
	cacheTTL      time.Duration
	pageSize      int
	logger        *zap.SugaredLogger
}

// NewCommunityService creates a CommunityService.
func NewCommunityService(
	communityRepo *repo.CommunityRepo,
	postRepo *repo.PostRepo,
	rdb *redis.Client,
	ai AIClient,
	cacheTTLSeconds, pageSize int,
	logger *zap.SugaredLogger,
) *CommunityService {
	return &CommunityService{
		communityRepo: communityRepo,
		postRepo:      postRepo,
		redis:         rdb,
		ai:            ai,
		cacheTTL:      time.Duration(cacheTTLSeconds) * time.Second,
		pageSize:      pageSize,
		logger:        logger,
	}
}

// CreateCommunity creates a new community.
func (s *CommunityService) CreateCommunity(ctx context.Context, name, description string) (*dbmodels.Community, error) {
	comm, err := s.communityRepo.Insert(ctx, &dbmodels.Community{
		Name:        name,
		Description: &description,
	})
	if err != nil {
		return nil, apierror.Internal("failed to create community")
	}
	return comm, nil
}

// JoinCommunity adds a user to a community. Idempotent — joining twice is a no-op.
func (s *CommunityService) JoinCommunity(ctx context.Context, userID, communityID uuid.UUID) error {
	// Verify community exists
	if _, err := s.communityRepo.GetByID(ctx, communityID); err != nil {
		return apierror.NotFound("community not found")
	}
	err := s.communityRepo.JoinMember(ctx, userID, communityID)
	if isPgForeignKeyViolation(err) {
		return apierror.Unauthorized("user not found or unauthorized")
	}
	if err != nil {
		return apierror.Internal("failed to join community")
	}
	return nil
}

// LeaveCommunity removes a user from a community.
func (s *CommunityService) LeaveCommunity(ctx context.Context, userID, communityID uuid.UUID) error {
	// Verify community exists
	if _, err := s.communityRepo.GetByID(ctx, communityID); err != nil {
		return apierror.NotFound("community not found")
	}
	err := s.communityRepo.LeaveMember(ctx, userID, communityID)
	if err != nil {
		return apierror.Internal("failed to leave community")
	}
	return nil
}

func isPgForeignKeyViolation(err error) bool {
	if err == nil {
		return false
	}
	if e, ok := err.(interface{ Get(byte) string }); ok {
		return e.Get('C') == "23503"
	}
	return false
}

// FeedPage returns a cursor-paginated feed page for a community.
// Cache-aside: try Redis first, fall back to Postgres. Never fail if Redis is down.
func (s *CommunityService) FeedPage(ctx context.Context, communityID uuid.UUID, cursorStr string) ([]*dbmodels.Post, string, error) {
	version, err := s.getFeedVersion(ctx, communityID)
	if err != nil {
		version = 0 // Redis down — fall through to Postgres
	}

	cacheKey := fmt.Sprintf(feedPageKey, communityID, version, cursorStr)

	// Try Redis cache
	if version > 0 {
		if posts, ok := s.getCachedFeed(ctx, cacheKey); ok {
			nextCursor := buildCursor(posts, s.pageSize)
			return posts, nextCursor, nil
		}
	}

	// Fall back to Postgres
	posts, err := s.fetchFromDB(ctx, communityID, cursorStr)
	if err != nil {
		return nil, "", apierror.Internal("failed to load feed")
	}

	// Cache the page
	if version > 0 {
		s.cacheFeed(ctx, cacheKey, posts)
	}

	nextCursor := buildCursor(posts, s.pageSize)
	return posts, nextCursor, nil
}

// IncrFeedVersion increments the generation counter for a community's feed cache.
// Called by the worker after publishing a post.
func (s *CommunityService) IncrFeedVersion(ctx context.Context, communityID uuid.UUID) {
	key := fmt.Sprintf(feedVersionKey, communityID)
	_ = s.redis.Incr(ctx, key).Err() // best-effort; never fail the caller
}

// CreateCommunityTag creates a tag for a community with a pre-computed embedding.
func (s *CommunityService) CreateCommunityTag(ctx context.Context, db *sqlx.DB, communityID uuid.UUID, name, description string) (*dbmodels.CommunityTag, error) {
	embedding, err := s.ai.Embed(ctx, description)
	if err != nil {
		return nil, apierror.Internal("failed to embed tag description")
	}
	tag := &dbmodels.CommunityTag{
		CommunityID: communityID,
		Name:        name,
		Description: description,
		Embedding:   pgvector.NewVector(embedding),
	}
	return s.communityRepo.InsertTag(ctx, tag)
}

// ListCommunities returns all communities and the user's joined community IDs.
func (s *CommunityService) ListCommunities(ctx context.Context, userID uuid.UUID) ([]*dbmodels.Community, map[uuid.UUID]bool, error) {
	communities, err := s.communityRepo.List(ctx)
	if err != nil {
		return nil, nil, err
	}
	joinedIDs, err := s.communityRepo.ListJoinedIDs(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	return communities, joinedIDs, nil
}

// --- cache helpers ---

func (s *CommunityService) getFeedVersion(ctx context.Context, communityID uuid.UUID) (int64, error) {
	key := fmt.Sprintf(feedVersionKey, communityID)
	v, err := s.redis.Get(ctx, key).Int64()
	if err == redis.Nil {
		// Initialize to 1
		_ = s.redis.Set(ctx, key, 1, 0).Err()
		return 1, nil
	}
	return v, err
}

func (s *CommunityService) getCachedFeed(ctx context.Context, key string) ([]*dbmodels.Post, bool) {
	data, err := s.redis.Get(ctx, key).Bytes()
	if err != nil {
		return nil, false
	}
	var posts []*dbmodels.Post
	if err := json.Unmarshal(data, &posts); err != nil {
		return nil, false
	}
	return posts, true
}

func (s *CommunityService) cacheFeed(ctx context.Context, key string, posts []*dbmodels.Post) {
	data, err := json.Marshal(posts)
	if err != nil {
		return
	}
	_ = s.redis.Set(ctx, key, data, s.cacheTTL).Err()
}

func (s *CommunityService) fetchFromDB(ctx context.Context, communityID uuid.UUID, cursorStr string) ([]*dbmodels.Post, error) {
	if cursorStr == "" {
		return s.postRepo.FeedPageFirst(ctx, communityID, s.pageSize)
	}
	var cursorTime time.Time
	var cursorID uuid.UUID
	if err := decodeCursor(cursorStr, &cursorTime, &cursorID); err != nil {
		return s.postRepo.FeedPageFirst(ctx, communityID, s.pageSize)
	}
	return s.postRepo.FeedPage(ctx, communityID, cursorTime, cursorID, s.pageSize)
}

// buildCursor returns the next cursor string if there are more pages.
func buildCursor(posts []*dbmodels.Post, pageSize int) string {
	if len(posts) < pageSize {
		return ""
	}
	last := posts[len(posts)-1]
	return encodeCursor(last.CreatedAt, last.ID)
}

func encodeCursor(t time.Time, id uuid.UUID) string {
	b, _ := json.Marshal(map[string]string{
		"t": t.UTC().Format(time.RFC3339Nano),
		"i": id.String(),
	})
	return string(b)
}

func decodeCursor(s string, t *time.Time, id *uuid.UUID) error {
	var m map[string]string
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		return err
	}
	parsed, err := time.Parse(time.RFC3339Nano, m["t"])
	if err != nil {
		return err
	}
	parsedID, err := uuid.Parse(m["i"])
	if err != nil {
		return err
	}
	*t = parsed
	*id = parsedID
	return nil
}
