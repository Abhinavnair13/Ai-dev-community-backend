package services_test

import (
	"context"
	"regexp"
	"testing"
	"time"

	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/services"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func setupPostService(t *testing.T) (*services.PostService, sqlmock.Sqlmock) {
	mockDB, mock, err := sqlmock.New()
	assert.NoError(t, err)

	sqlxDB := sqlx.NewDb(mockDB, "sqlmock")
	logger := zap.NewExample().Sugar()

	postRepo := repo.NewPostRepo(sqlxDB, logger)
	commRepo := repo.NewCommunityRepo(sqlxDB, logger)
	jobRepo := repo.NewJobRepo(sqlxDB, logger)

	svc := services.NewPostService(postRepo, commRepo, jobRepo, sqlxDB, logger)
	return svc, mock
}

func TestPostService_CreatePost(t *testing.T) {
	svc, mock := setupPostService(t)

	t.Run("Success", func(t *testing.T) {
		commID := uuid.New()
		userID := uuid.New()
		title := "Test Post"
		body := "Test Body"

		// 1. Verify community exists
		rows := sqlmock.NewRows([]string{"id", "name", "description"}).
			AddRow(commID, "Golang", "Go devs")
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM communities WHERE id = $1`)).
			WithArgs(commID).
			WillReturnRows(rows)

		// 2. Transaction for Post + Job
		mock.ExpectBegin()

		mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO posts`)).
			WillReturnResult(sqlmock.NewResult(1, 1))
		
		mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO jobs`)).
			WillReturnResult(sqlmock.NewResult(1, 1))

		mock.ExpectCommit()

		res, err := svc.CreatePost(context.Background(), commID, userID, title, body)

		require.NoError(t, err)
		assert.NotNil(t, res)
		assert.Equal(t, title, res.Post.Title)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestPostService_DeletePost(t *testing.T) {
	svc, mock := setupPostService(t)

	t.Run("Success", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()

		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM posts WHERE id = $1 AND user_id = $2`)).
			WithArgs(postID, userID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		err := svc.DeletePost(context.Background(), postID, userID)

		assert.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	
	t.Run("Failure - Not Author", func(t *testing.T) {
		postID := uuid.New()
		userID := uuid.New()

		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM posts WHERE id = $1 AND user_id = $2`)).
			WithArgs(postID, userID).
			WillReturnResult(sqlmock.NewResult(0, 0)) // No rows affected = not owner or not found

		err := svc.DeletePost(context.Background(), postID, userID)

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "post not found or you are not the author")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestPostService_GetUserPosts(t *testing.T) {
	svc, mock := setupPostService(t)

	t.Run("Success", func(t *testing.T) {
		userID := uuid.New()

		rows := sqlmock.NewRows([]string{"id", "community_id", "user_id", "title", "body", "status", "tag", "rejection_reason", "human_readable_rejection_reason", "created_at"}).
			AddRow(uuid.New(), uuid.New(), userID, "Title1", "Body1", "published", "", nil, nil, time.Now())

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, community_id, user_id, title, body, status, tag, rejection_reason, human_readable_rejection_reason, created_at FROM posts WHERE user_id = $1 ORDER BY created_at DESC, id DESC`)).
			WithArgs(userID).
			WillReturnRows(rows)

		posts, err := svc.GetUserPosts(context.Background(), userID)

		assert.NoError(t, err)
		assert.Len(t, posts, 1)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
