package controllers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	"developer-community/backend/internal/api/apiModels"
	"developer-community/backend/internal/api/controllers"
	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/services"
	"developer-community/backend/middlewares"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func setupPostController(t *testing.T) (*gin.Engine, sqlmock.Sqlmock, uuid.UUID) {
	gin.SetMode(gin.TestMode)
	mockDB, mock, err := sqlmock.New()
	assert.NoError(t, err)

	sqlxDB := sqlx.NewDb(mockDB, "sqlmock")
	logger := zap.NewNop().Sugar()
	postRepo := repo.NewPostRepo(sqlxDB, logger)
	commRepo := repo.NewCommunityRepo(sqlxDB, logger)
	jobRepo := repo.NewJobRepo(sqlxDB, logger)

	svc := services.NewPostService(postRepo, commRepo, jobRepo, sqlxDB, logger)
	ctrl := controllers.NewPostController(svc, logger)

	r := gin.Default()
	
	testUserID := uuid.New()
	r.Use(func(c *gin.Context) {
		c.Set(middlewares.UserIDKey, testUserID)
		c.Next()
	})

	r.POST("/api/posts", ctrl.Create)
	r.DELETE("/api/posts/:id", ctrl.Delete)
	r.GET("/api/posts/my", ctrl.ListMyPosts)

	return r, mock, testUserID
}

func TestPostController_Create(t *testing.T) {
	r, mock, _ := setupPostController(t)

	t.Run("Success", func(t *testing.T) {
		commID := uuid.New()
		reqBody := apiModels.CreatePostRequest{
			CommunityID: commID.String(),
			Title:       "Valid Title",
			Body:        "Valid Body Content",
		}
		body, _ := json.Marshal(reqBody)
		req, _ := http.NewRequest(http.MethodPost, "/api/posts", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")

		// 1. Verify community exists
		rows := sqlmock.NewRows([]string{"id", "name", "description", "created_at"}).AddRow(commID, "TestComm", "desc", time.Now())
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM communities WHERE id = $1`)).WithArgs(commID).WillReturnRows(rows)

		// 2. Insert Post & Job
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO posts`)).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO jobs`)).WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusAccepted, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Failure - Validation", func(t *testing.T) {
		reqBody := apiModels.CreatePostRequest{
			Title: "Missing body and comm",
		}
		body, _ := json.Marshal(reqBody)
		req, _ := http.NewRequest(http.MethodPost, "/api/posts", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

func TestPostController_Delete(t *testing.T) {
	r, mock, testUserID := setupPostController(t)

	t.Run("Success", func(t *testing.T) {
		postID := uuid.New()
		
		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM posts WHERE id = $1 AND user_id = $2`)).
			WithArgs(postID, testUserID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		req, _ := http.NewRequest(http.MethodDelete, "/api/posts/"+postID.String(), nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Failure - Forbidden", func(t *testing.T) {
		postID := uuid.New()
		
		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM posts WHERE id = $1 AND user_id = $2`)).
			WithArgs(postID, testUserID).
			WillReturnResult(sqlmock.NewResult(0, 0))

		req, _ := http.NewRequest(http.MethodDelete, "/api/posts/"+postID.String(), nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusNotFound, w.Code) // The controller returns the error mapped to NotFound 
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestPostController_ListMyPosts(t *testing.T) {
	r, mock, testUserID := setupPostController(t)

	t.Run("Success", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{"id", "community_id", "user_id", "title", "body", "status", "tag", "rejection_reason", "human_readable_rejection_reason", "created_at"}).
			AddRow(uuid.New(), uuid.New(), testUserID, "Title1", "Body1", "published", "", nil, nil, time.Now())
		mock.ExpectQuery(`[\s\S]*SELECT id, community_id, user_id, title, body, status, tag, rejection_reason, human_readable_rejection_reason, created_at[\s\S]*FROM posts[\s\S]*WHERE user_id = \$1[\s\S]*ORDER BY created_at DESC, id DESC`).
			WithArgs(testUserID).
			WillReturnRows(rows)

		req, _ := http.NewRequest(http.MethodGet, "/api/posts/my", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
