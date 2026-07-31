package controllers_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"developer-community/backend/internal/api/controllers"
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

func setupFeedController(t *testing.T) (*gin.Engine, sqlmock.Sqlmock) {
	gin.SetMode(gin.TestMode)
	mockDB, mock, err := sqlmock.New()
	assert.NoError(t, err)

	sqlxDB := sqlx.NewDb(mockDB, "sqlmock")
	logger := zap.NewNop().Sugar()
	postRepo := repo.NewPostRepo(sqlxDB, logger)
	commRepo := repo.NewCommunityRepo(sqlxDB, logger)
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:0"}) // Will fail and fallback to db

	commSvc := services.NewCommunityService(commRepo, postRepo, rdb, nil, 60, 10, logger)
	feedCtrl := controllers.NewFeedController(commSvc, logger)

	r := gin.Default()
	r.Use(func(c *gin.Context) {
		c.Set(middlewares.UserIDKey, uuid.New())
		c.Next()
	})
	r.GET("/api/feed/community/:id", feedCtrl.GetFeed)

	return r, mock
}

func TestFeedController_GetFeed(t *testing.T) {
	r, mock := setupFeedController(t)

	t.Run("Success", func(t *testing.T) {
		commID := uuid.New()
		
		// Falls back to DB due to nil redis connection
		rows := sqlmock.NewRows([]string{"id", "title", "created_at"}).
			AddRow(uuid.New(), "Post1", time.Now())
			
		mock.ExpectQuery(`[\s\S]*SELECT id, community_id, user_id, title, body, status, tag, rejection_reason, human_readable_rejection_reason, created_at[\s\S]*FROM posts[\s\S]*WHERE community_id = \$1 AND status = 'published'[\s\S]*ORDER BY created_at DESC, id DESC LIMIT \$2`).
			WithArgs(commID, 10).
			WillReturnRows(rows)

		req, _ := http.NewRequest(http.MethodGet, "/api/feed/community/"+commID.String(), nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Contains(t, w.Body.String(), "Post1")
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
