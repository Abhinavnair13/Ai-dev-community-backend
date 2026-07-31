package controllers_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"developer-community/backend/internal/api/apiModels"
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

func setupCommunityController(t *testing.T) (*gin.Engine, sqlmock.Sqlmock, uuid.UUID) {
	gin.SetMode(gin.TestMode)
	mockDB, mock, err := sqlmock.New()
	assert.NoError(t, err)

	sqlxDB := sqlx.NewDb(mockDB, "sqlmock")
	logger := zap.NewNop().Sugar()
	commRepo := repo.NewCommunityRepo(sqlxDB, logger)
	postRepo := repo.NewPostRepo(sqlxDB, logger)
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:0"})

	svc := services.NewCommunityService(commRepo, postRepo, rdb, nil, 60, 10, logger)
	ctrl := controllers.NewCommunityController(svc, logger)

	r := gin.Default()
	
	testUserID := uuid.New()
	// Mock auth middleware to inject user ID
	r.Use(func(c *gin.Context) {
		c.Set(middlewares.UserIDKey, testUserID)
		c.Next()
	})

	r.POST("/api/communities", ctrl.Create)
	r.GET("/api/communities", ctrl.List)
	r.POST("/api/communities/:id/join", ctrl.Join)
	r.DELETE("/api/communities/:id/leave", ctrl.Leave)

	return r, mock, testUserID
}

func TestCommunityController_Create(t *testing.T) {
	r, mock, _ := setupCommunityController(t)

	t.Run("Success", func(t *testing.T) {
		reqBody := apiModels.CreateCommunityRequest{
			Name:        "Golang",
			Description: "Go Developers",
		}
		body, _ := json.Marshal(reqBody)
		req, _ := http.NewRequest(http.MethodPost, "/api/communities", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")

		commID := uuid.New()
		rows := sqlmock.NewRows([]string{"id", "name", "description"}).
			AddRow(commID, reqBody.Name, reqBody.Description)

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO communities (name, description) VALUES ($1, $2) RETURNING id, name, description, created_at`)).
			WillReturnRows(rows)

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Failure - Validation", func(t *testing.T) {
		reqBody := apiModels.CreateCommunityRequest{
			Description: "Missing Name",
		}
		body, _ := json.Marshal(reqBody)
		req, _ := http.NewRequest(http.MethodPost, "/api/communities", bytes.NewBuffer(body))
		req.Header.Set("Content-Type", "application/json")

		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})
}

func TestCommunityController_Join(t *testing.T) {
	r, mock, testUserID := setupCommunityController(t)

	t.Run("Success", func(t *testing.T) {
		commID := uuid.New()
		
		rows := sqlmock.NewRows([]string{"id", "name", "description"}).
			AddRow(commID, "Golang", "Go devs")
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM communities WHERE id = $1`)).
			WithArgs(commID).
			WillReturnRows(rows)

		mock.ExpectExec(regexp.QuoteMeta(`INSERT INTO community_memberships (user_id, community_id, role) VALUES ($1, $2, 'member') ON CONFLICT (user_id, community_id) DO NOTHING`)).
			WithArgs(testUserID, commID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		req, _ := http.NewRequest(http.MethodPost, "/api/communities/"+commID.String()+"/join", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestCommunityController_Leave(t *testing.T) {
	r, mock, testUserID := setupCommunityController(t)

	t.Run("Success", func(t *testing.T) {
		commID := uuid.New()
		
		rows := sqlmock.NewRows([]string{"id", "name", "description"}).
			AddRow(commID, "Golang", "Go devs")
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM communities WHERE id = $1`)).
			WithArgs(commID).
			WillReturnRows(rows)

		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM community_memberships WHERE user_id = $1 AND community_id = $2`)).
			WithArgs(testUserID, commID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		req, _ := http.NewRequest(http.MethodDelete, "/api/communities/"+commID.String()+"/leave", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	
	t.Run("Failure - Not Found", func(t *testing.T) {
		commID := uuid.New()
		
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM communities WHERE id = $1`)).
			WithArgs(commID).
			WillReturnError(assert.AnError)

		req, _ := http.NewRequest(http.MethodDelete, "/api/communities/"+commID.String()+"/leave", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestCommunityController_List(t *testing.T) {
	r, mock, testUserID := setupCommunityController(t)

	t.Run("Success", func(t *testing.T) {
		commID1 := uuid.New()

		commRows := sqlmock.NewRows([]string{"id", "name", "description"}).
			AddRow(commID1, "C1", "Desc1")
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM communities ORDER BY created_at DESC`)).
			WillReturnRows(commRows)

		joinRows := sqlmock.NewRows([]string{"community_id"}).
			AddRow(commID1)
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT community_id FROM community_memberships WHERE user_id = $1`)).
			WithArgs(testUserID).
			WillReturnRows(joinRows)

		req, _ := http.NewRequest(http.MethodGet, "/api/communities", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
