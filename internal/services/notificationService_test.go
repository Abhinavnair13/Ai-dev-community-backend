package services_test

import (
	"context"
	"regexp"
	"testing"
	"time"

	"developer-community/backend/internal/realtime"
	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/services"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func setupNotificationService(t *testing.T) (*services.NotificationService, sqlmock.Sqlmock) {
	mockDB, mock, err := sqlmock.New()
	assert.NoError(t, err)

	sqlxDB := sqlx.NewDb(mockDB, "sqlmock")
	logger := zap.NewNop().Sugar()

	notifRepo := repo.NewNotificationRepo(sqlxDB, logger)
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:0"})
	pubsub := realtime.NewPubSub(rdb)

	svc := services.NewNotificationService(notifRepo, pubsub, logger)
	return svc, mock
}

func TestNotificationService_ListUnread(t *testing.T) {
	svc, mock := setupNotificationService(t)

	t.Run("Success", func(t *testing.T) {
		userID := uuid.New()

		rows := sqlmock.NewRows([]string{"id", "user_id", "message", "read_at", "created_at"}).
			AddRow(uuid.New(), userID, "Test Notif", nil, time.Now())

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, post_id, message, read_at, created_at FROM notifications WHERE user_id = $1 AND read_at IS NULL ORDER BY created_at DESC`)).
			WithArgs(userID).
			WillReturnRows(rows)

		notifs, err := svc.ListUnread(context.Background(), userID)

		assert.NoError(t, err)
		assert.Len(t, notifs, 1)
		assert.Equal(t, "Test Notif", notifs[0].Message)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestNotificationService_MarkRead(t *testing.T) {
	svc, mock := setupNotificationService(t)

	t.Run("Success", func(t *testing.T) {
		notifID := uuid.New()
		userID := uuid.New()

		mock.ExpectExec(regexp.QuoteMeta(`UPDATE notifications SET read_at = now() WHERE id = $1 AND user_id = $2`)).
			WithArgs(notifID, userID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		err := svc.MarkRead(context.Background(), notifID, userID)

		assert.NoError(t, err)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	
	t.Run("Failure - Not Found or Forbidden", func(t *testing.T) {
		notifID := uuid.New()
		userID := uuid.New()

		mock.ExpectExec(regexp.QuoteMeta(`UPDATE notifications SET read_at = now() WHERE id = $1 AND user_id = $2`)).
			WithArgs(notifID, userID).
			WillReturnResult(sqlmock.NewResult(0, 0))

		err := svc.MarkRead(context.Background(), notifID, userID)

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "notification not found")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
