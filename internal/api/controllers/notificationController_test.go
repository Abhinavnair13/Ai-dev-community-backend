package controllers_test

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"developer-community/backend/internal/api/controllers"
	"developer-community/backend/internal/realtime"
	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/services"
	"developer-community/backend/middlewares"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func setupNotificationController(t *testing.T) (*gin.Engine, sqlmock.Sqlmock, uuid.UUID) {
	gin.SetMode(gin.TestMode)
	mockDB, mock, err := sqlmock.New()
	assert.NoError(t, err)

	sqlxDB := sqlx.NewDb(mockDB, "sqlmock")
	logger := zap.NewNop().Sugar()
	notifRepo := repo.NewNotificationRepo(sqlxDB, logger)
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:0"})
	pubsub := realtime.NewPubSub(rdb)

	notifSvc := services.NewNotificationService(notifRepo, pubsub, logger)
	ctrl := controllers.NewNotificationController(notifSvc, logger)

	r := gin.Default()
	
	testUserID := uuid.New()
	r.Use(func(c *gin.Context) {
		c.Set(middlewares.UserIDKey, testUserID)
		c.Next()
	})

	r.GET("/api/notifications", ctrl.List)
	r.POST("/api/notifications/:id/read", ctrl.MarkRead)

	return r, mock, testUserID
}

func TestNotificationController_List(t *testing.T) {
	r, mock, testUserID := setupNotificationController(t)

	t.Run("Success", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{"id", "user_id", "message", "read_at", "created_at"}).
			AddRow(uuid.New(), testUserID, "Test Message", nil, time.Now())
			
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT id, user_id, post_id, message, read_at, created_at FROM notifications WHERE user_id = $1 AND read_at IS NULL ORDER BY created_at DESC`)).
			WithArgs(testUserID).
			WillReturnRows(rows)

		req, _ := http.NewRequest(http.MethodGet, "/api/notifications", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestNotificationController_MarkRead(t *testing.T) {
	r, mock, testUserID := setupNotificationController(t)

	t.Run("Success", func(t *testing.T) {
		notifID := uuid.New()
		
		mock.ExpectExec(regexp.QuoteMeta(`UPDATE notifications SET read_at = now() WHERE id = $1 AND user_id = $2`)).
			WithArgs(notifID, testUserID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		req, _ := http.NewRequest(http.MethodPost, "/api/notifications/"+notifID.String()+"/read", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	
	t.Run("Failure - Not Found/Forbidden", func(t *testing.T) {
		notifID := uuid.New()
		
		mock.ExpectExec(regexp.QuoteMeta(`UPDATE notifications SET read_at = now() WHERE id = $1 AND user_id = $2`)).
			WithArgs(notifID, testUserID).
			WillReturnResult(sqlmock.NewResult(0, 0))

		req, _ := http.NewRequest(http.MethodPost, "/api/notifications/"+notifID.String()+"/read", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
