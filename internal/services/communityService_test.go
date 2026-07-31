package services_test

import (
	"context"
	"regexp"
	"testing"

	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/services"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

// Dummy AI client for testing
type dummyAI struct{}
func (dummyAI) Embed(ctx context.Context, text string) ([]float32, error) {
	return []float32{1.0, 2.0}, nil
}

func setupCommunityService(t *testing.T) (*services.CommunityService, sqlmock.Sqlmock) {
	mockDB, mock, err := sqlmock.New()
	assert.NoError(t, err)

	sqlxDB := sqlx.NewDb(mockDB, "sqlmock")
	logger := zap.NewNop().Sugar()
	commRepo := repo.NewCommunityRepo(sqlxDB, logger)
	postRepo := repo.NewPostRepo(sqlxDB, logger)

	// Dummy redis client that will fail to connect (fallback to db)
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:0"})

	svc := services.NewCommunityService(commRepo, postRepo, rdb, dummyAI{}, 60, 10, logger)
	return svc, mock
}

func TestCommunityService_CreateCommunity(t *testing.T) {
	svc, mock := setupCommunityService(t)

	t.Run("Success", func(t *testing.T) {
		commID := uuid.New()
		name := "Golang"
		desc := "Go developers"

		rows := sqlmock.NewRows([]string{"id", "name", "description"}).
			AddRow(commID, name, desc)

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO communities (name, description) VALUES ($1, $2) RETURNING id, name, description, created_at`)).
			WithArgs(name, desc).
			WillReturnRows(rows)

		comm, err := svc.CreateCommunity(context.Background(), name, desc)

		assert.NoError(t, err)
		assert.Equal(t, commID, comm.ID)
		assert.Equal(t, name, comm.Name)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestCommunityService_JoinCommunity(t *testing.T) {
	svc, mock := setupCommunityService(t)

	t.Run("Success", func(t *testing.T) {
		userID := uuid.New()
		commID := uuid.New()

		// 1. Verify community exists
		rows := sqlmock.NewRows([]string{"id", "name", "description"}).
			AddRow(commID, "Golang", "Go devs")
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM communities WHERE id = $1`)).
			WithArgs(commID).
			WillReturnRows(rows)

		// 2. Insert member
		mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO community_memberships (user_id, community_id, role) VALUES ($1, $2, 'member') ON CONFLICT (user_id, community_id) DO NOTHING`)).
			WithArgs(userID, commID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		err := svc.JoinCommunity(context.Background(), userID, commID)

		assert.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Failure - Community Not Found", func(t *testing.T) {
		userID := uuid.New()
		commID := uuid.New()

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM communities WHERE id = $1`)).
			WithArgs(commID).
			WillReturnError(assert.AnError) // Simulate not found

		err := svc.JoinCommunity(context.Background(), userID, commID)

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "community not found")
	})
}

func TestCommunityService_LeaveCommunity(t *testing.T) {
	svc, mock := setupCommunityService(t)

	t.Run("Success", func(t *testing.T) {
		userID := uuid.New()
		commID := uuid.New()

		// 1. Verify community exists
		rows := sqlmock.NewRows([]string{"id", "name", "description"}).
			AddRow(commID, "Golang", "Go devs")
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM communities WHERE id = $1`)).
			WithArgs(commID).
			WillReturnRows(rows)

		// 2. Delete member
		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM community_memberships WHERE user_id = $1 AND community_id = $2`)).
			WithArgs(userID, commID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		err := svc.LeaveCommunity(context.Background(), userID, commID)

		assert.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestCommunityService_ListCommunities(t *testing.T) {
	svc, mock := setupCommunityService(t)

	t.Run("Success", func(t *testing.T) {
		userID := uuid.New()
		commID1 := uuid.New()
		commID2 := uuid.New()

		commRows := sqlmock.NewRows([]string{"id", "name", "description"}).
			AddRow(commID1, "C1", "Desc1").
			AddRow(commID2, "C2", "Desc2")

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM communities ORDER BY created_at DESC`)).
			WillReturnRows(commRows)

		joinRows := sqlmock.NewRows([]string{"community_id"}).
			AddRow(commID1)

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT community_id FROM community_memberships WHERE user_id = $1`)).
			WithArgs(userID).
			WillReturnRows(joinRows)

		comms, joined, err := svc.ListCommunities(context.Background(), userID)

		assert.NoError(t, err)
		assert.Len(t, comms, 2)
		assert.True(t, joined[commID1])
		assert.False(t, joined[commID2])
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
