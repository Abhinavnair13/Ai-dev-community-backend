package controllers

import (
	"fmt"
	"io"
	"net/http"
	"strings"

	"developer-community/backend/internal/realtime"
	"developer-community/backend/internal/services"
	"developer-community/backend/middlewares"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

// StreamController handles GET /notifications/stream (SSE).
type StreamController struct {
	pubsub  *realtime.PubSub
	logger  *zap.SugaredLogger
	authSvc *services.AuthService
}

// NewStreamController creates a StreamController.
func NewStreamController(pubsub *realtime.PubSub, logger *zap.SugaredLogger, authSvc *services.AuthService) *StreamController {
	return &StreamController{pubsub: pubsub, logger: logger, authSvc: authSvc}
}

// Stream handles GET /notifications/stream.
// Accepts JWT via Authorization header OR ?token= query param because native
// EventSource in browsers cannot send custom headers.
// Does NOT query Postgres per message — Postgres is source of truth only for
// the catch-up fetch (GET /notifications?unread=true).
func (ctrl *StreamController) Stream(c *gin.Context) {
	ctrl.logger.Debugf("Executing Stream")
	var userID uuid.UUID

	if idVal, exists := c.Get(middlewares.UserIDKey); exists {
		// Set by AuthMiddleware (Authorization: Bearer ...)
		userID = idVal.(uuid.UUID)
	} else {
		// Fallback: token passed as ?token= query param (EventSource workaround)
		tokenStr := c.Query("token")
		if tokenStr == "" {
			header := c.GetHeader("Authorization")
			tokenStr = strings.TrimPrefix(header, "Bearer ")
		}
		if tokenStr == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
			return
		}
		id, err := ctrl.authSvc.ValidateToken(tokenStr)
		if err != nil {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid token"})
			return
		}
		userID = id
	}

	// Set SSE headers
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no") // disable nginx proxy buffering

	// Subscribe to user's Redis channel
	sub := ctrl.pubsub.Subscribe(c.Request.Context(), userID.String())
	defer sub.Close()

	ctrl.logger.Infof("SSE client connected, user_id: %s", userID.String())

	ch := sub.Channel()
	clientGone := c.Request.Context().Done()

	c.Stream(func(w io.Writer) bool {
		select {
		case <-clientGone:
			ctrl.logger.Infof("SSE client disconnected, user_id: %s", userID.String())
			return false
		case msg, ok := <-ch:
			if !ok {
				return false
			}
			// Forward Redis Pub/Sub payload verbatim as SSE message
			fmt.Fprintf(w, "data: %s\n\n", msg.Payload)
			return true
		}
	})
}
