package controllers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"developer-community/backend/internal/api/controllers"
	"developer-community/backend/internal/realtime"
	"developer-community/backend/internal/services"
	"developer-community/backend/middlewares"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

type closeNotifierRecorder struct {
	*httptest.ResponseRecorder
	closeChan chan bool
}

func (c *closeNotifierRecorder) CloseNotify() <-chan bool {
	return c.closeChan
}

func setupStreamController(t *testing.T) (*gin.Engine, uuid.UUID, *realtime.PubSub, *redis.Client) {
	gin.SetMode(gin.TestMode)
	
	logger := zap.NewExample().Sugar()
	
	// Create a real redis client but it might not connect. 
	// To test event delivery, it's easiest if it can actually connect or just mock it.
	// Since testing pubsub with go-redis mock is complex, we will just test the controller logic 
	// using a client that will fail to connect (fallback/disconnects quickly) or we just test the setup.
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:0"})
	pubsub := realtime.NewPubSub(rdb)
	
	// authSvc can be nil because we inject userID via middleware
	streamCtrl := controllers.NewStreamController(pubsub, logger, &services.AuthService{})

	r := gin.Default()
	
	testUserID := uuid.New()
	r.Use(func(c *gin.Context) {
		c.Set(middlewares.UserIDKey, testUserID)
		c.Next()
	})

	r.GET("/api/stream", streamCtrl.Stream)

	return r, testUserID, pubsub, rdb
}

func TestStreamController_Stream(t *testing.T) {
	r, _, _, _ := setupStreamController(t)

	t.Run("Success and Disconnection", func(t *testing.T) {
		// Use a context that cancels quickly to simulate client disconnection
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()

		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "/api/stream", nil)
		w := &closeNotifierRecorder{
			ResponseRecorder: httptest.NewRecorder(),
			closeChan:        make(chan bool, 1),
		}
		
		r.ServeHTTP(w, req)

		// Assert headers are set correctly for SSE
		assert.Equal(t, "text/event-stream", w.Header().Get("Content-Type"))
		assert.Equal(t, "no-cache", w.Header().Get("Cache-Control"))
		assert.Equal(t, "keep-alive", w.Header().Get("Connection"))
	})
}
