package controllers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"regexp"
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
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

type dummyAI struct{}
func (dummyAI) Embed(ctx context.Context, text string) ([]float32, error) {
	return []float32{1.0}, nil
}

func setupSearchController(t *testing.T) (*gin.Engine, sqlmock.Sqlmock) {
	gin.SetMode(gin.TestMode)
	mockDB, mock, err := sqlmock.New()
	assert.NoError(t, err)

	sqlxDB := sqlx.NewDb(mockDB, "sqlmock")
	logger := zap.NewNop().Sugar()
	postRepo := repo.NewPostRepo(sqlxDB, logger)
	
	searchSvc := services.NewSearchService(postRepo, dummyAI{}, logger)
	searchCtrl := controllers.NewSearchController(searchSvc, logger)
	relatedCtrl := controllers.NewRelatedController(searchSvc, logger)

	r := gin.Default()
	// Dummy auth middleware isn't needed unless these are protected.
	r.Use(func(c *gin.Context) {
		c.Set(middlewares.UserIDKey, uuid.New())
		c.Next()
	})

	r.GET("/api/search/posts", searchCtrl.Search)
	r.GET("/api/posts/:id/related", relatedCtrl.Related)

	return r, mock
}

func TestSearchController_Search(t *testing.T) {
	r, mock := setupSearchController(t)

	t.Run("Success", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{"id", "title", "body", "created_at"}).
			AddRow(uuid.New(), "Title1", "Body1", time.Now())
			
		// Uses semantic search which queries with pgvector
		mock.ExpectQuery(`[\s\S]*SELECT id, community_id, user_id, title, body, status, tag, created_at[\s\S]*FROM posts[\s\S]*WHERE status = 'published' AND embedding IS NOT NULL[\s\S]*ORDER BY embedding <=> \$1[\s\S]*LIMIT \$2`).
			WithArgs(sqlmock.AnyArg(), 10).
			WillReturnRows(rows)

		req, _ := http.NewRequest(http.MethodGet, "/api/search/posts?q=golang", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
	
	t.Run("Success - Empty", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{"id", "title", "body", "created_at"})
		mock.ExpectQuery(`[\s\S]*SELECT id, community_id, user_id, title, body, status, tag, created_at[\s\S]*FROM posts[\s\S]*WHERE status = 'published' AND embedding IS NOT NULL[\s\S]*ORDER BY embedding <=> \$1[\s\S]*LIMIT \$2`).
			WithArgs(sqlmock.AnyArg(), 10).
			WillReturnRows(rows)

		req, _ := http.NewRequest(http.MethodGet, "/api/search/posts?q=empty", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "[]", w.Body.String()) // Returns empty json array
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestRelatedController_Related(t *testing.T) {
	r, mock := setupSearchController(t)

	t.Run("Success", func(t *testing.T) {
		postID := uuid.New()
		
		// 1. Get post
		// the embedding field uses pgvector vector type, we can return a string representation for mock
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM posts WHERE id = $1`)).
			WithArgs(postID).
			WillReturnRows(sqlmock.NewRows([]string{"id", "embedding"}).AddRow(postID, "[1,2]"))
		
		// 2. Get related
		mock.ExpectQuery(`[\s\S]*SELECT id, community_id, user_id, title, body, status, tag, created_at[\s\S]*FROM posts[\s\S]*WHERE status = 'published'[\s\S]*AND embedding IS NOT NULL[\s\S]*AND id != \$2[\s\S]*ORDER BY embedding <=> \$1[\s\S]*LIMIT \$3`).
			WithArgs(sqlmock.AnyArg(), postID, 5).
			WillReturnRows(sqlmock.NewRows([]string{"id", "title"}).AddRow(uuid.New(), "RelatedTitle"))

		req, _ := http.NewRequest(http.MethodGet, "/api/posts/"+postID.String()+"/related", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		t.Logf("Response: %s", w.Body.String())

		assert.Equal(t, http.StatusOK, w.Code)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
