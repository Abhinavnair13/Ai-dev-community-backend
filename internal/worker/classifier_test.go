package worker

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"developer-community/backend/internal/realtime"
	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/repo/dbmodels"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

type mockAI struct {
	embedFunc func(ctx context.Context, text string) ([]float32, error)
}
func (m *mockAI) Embed(ctx context.Context, text string) ([]float32, error) {
	return m.embedFunc(ctx, text)
}

func setupClassifier(t *testing.T, ai *mockAI) (*Classifier, sqlmock.Sqlmock) {
	mockDB, mock, err := sqlmock.New()
	assert.NoError(t, err)

	sqlxDB := sqlx.NewDb(mockDB, "sqlmock")
	logger := zap.NewExample().Sugar()
	postRepo := repo.NewPostRepo(sqlxDB, logger)
	commRepo := repo.NewCommunityRepo(sqlxDB, logger)
	jobRepo := repo.NewJobRepo(sqlxDB, logger)
	notifRepo := repo.NewNotificationRepo(sqlxDB, logger)

	rdb := redis.NewClient(&redis.Options{Addr: "localhost:0"})
	pubsub := realtime.NewPubSub(rdb)

	cfg := ClassifierConfig{
		Threshold:     0.8,
		MaxAttempts:   3,
		BatchSize:     10,
		PollInterval:  1 * time.Second,
		ClassifyDelay: 1 * time.Millisecond,
	}
	classifier := NewClassifier(postRepo, commRepo, jobRepo, notifRepo, ai, pubsub, logger, cfg)
	return classifier, mock
}

func TestClassifier_ProcessJob_Success(t *testing.T) {
	ai := &mockAI{
		embedFunc: func(ctx context.Context, text string) ([]float32, error) {
			return []float32{1.0, 0.0}, nil // high similarity to tag {1.0, 0.0}
		},
	}
	classifier, mock := setupClassifier(t, ai)

	jobID := uuid.New()
	postID := uuid.New()
	commID := uuid.New()
	userID := uuid.New()

	job := &dbmodels.Job{
		ID:     jobID,
		PostID: postID,
	}

	// 1. Get post
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM posts WHERE id = $1`)).
		WithArgs(postID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "community_id", "user_id", "title", "body"}).
			AddRow(postID, commID, userID, "Test Title", "Test Body"))

	// 2. Get tags
	// pgvector doesn't serialize easily via strings for sqlmock out-of-the-box in all formats, 
	// but we can mock a tag result. The tag parsing expects pgvector.Vector.
	// Since we can't easily mock the pgvector result string parsing for sqlmock without a custom type, 
	// wait, pgvector-go handles string parsing "[1,0]" natively.
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, community_id, name, description, embedding FROM community_tags WHERE community_id = $1`)).
		WithArgs(commID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "community_id", "name", "description", "embedding"}).
			AddRow(uuid.New(), commID, "golang", "desc", "[1,0]"))

	// 3. Update post as published
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE posts SET status = 'published', tag = $2, embedding = $3 WHERE id = $1`)).
		WithArgs(postID, "golang", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))

	// 4. Check notif exists
	mock.ExpectQuery(`(?s).*SELECT COUNT\(1\) FROM notifications WHERE post_id = \$1.*`).
		WithArgs(postID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))

	// 5. Insert notif
	mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO notifications (user_id, post_id, message) VALUES ($1, $2, $3) RETURNING id, user_id, post_id, message, read_at, created_at`)).
		WillReturnRows(sqlmock.NewRows([]string{"id", "user_id", "post_id", "message", "read_at", "created_at"}).
			AddRow(uuid.New(), userID, postID, "Your post \"Test Title\" was published with tag #golang!", nil, time.Now()))

	// 6. Mark job done
	mock.ExpectExec(regexp.QuoteMeta(`UPDATE jobs SET status = 'done'`)).
		WithArgs(jobID).
		WillReturnResult(sqlmock.NewResult(1, 1))

	// Execute processJob synchronously
	classifier.processJob(context.Background(), job)

	assert.NoError(t, mock.ExpectationsWereMet())
}

func TestClassifier_ProcessJob_RetryAndFinalFailure(t *testing.T) {
	// Let's test the retry logic which will take > 15s because of the hardcoded time.After(5s) and time.After(10s)
	// We'll use t.Parallel() to not block other tests if needed, or just let it run.
	if testing.Short() {
		t.Skip("Skipping time-consuming retry test in short mode")
	}

	callCount := 0
	ai := &mockAI{
		embedFunc: func(ctx context.Context, text string) ([]float32, error) {
			callCount++
			return nil, errors.New("ai error")
		},
	}
	classifier, mock := setupClassifier(t, ai)

	jobID := uuid.New()
	postID := uuid.New()
	commID := uuid.New()
	userID := uuid.New()

	job := &dbmodels.Job{
		ID:     jobID,
		PostID: postID,
	}

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM posts WHERE id = $1`)).
		WithArgs(postID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "community_id", "user_id", "title", "body"}).
			AddRow(postID, commID, userID, "Title", "Body"))

	mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, community_id, name, description, embedding FROM community_tags WHERE community_id = $1`)).
		WithArgs(commID).
		WillReturnRows(sqlmock.NewRows([]string{"id", "community_id", "name", "description", "embedding"}).
			AddRow(uuid.New(), commID, "golang", "desc", "[1,0]"))

	// After 3 failures, it will handleFailure
	mock.ExpectQuery(regexp.QuoteMeta(`SELECT attempts FROM jobs WHERE id = $1`)).
		WithArgs(jobID).
		WillReturnRows(sqlmock.NewRows([]string{"attempts"}).AddRow(3))

	mock.ExpectExec(`[\s\S]*UPDATE jobs SET status = 'failed'[\s\S]*`).
		WithArgs(jobID).
		WillReturnResult(sqlmock.NewResult(1, 1))

	start := time.Now()
	classifier.processJob(context.Background(), job)
	duration := time.Since(start)

	assert.GreaterOrEqual(t, duration, 15*time.Second) // 5s + 10s wait
	assert.Equal(t, 3, callCount)
	assert.NoError(t, mock.ExpectationsWereMet())
}

