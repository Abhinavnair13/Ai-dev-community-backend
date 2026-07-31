package controllers

import (
	"net/http"

	"go.uber.org/zap"

	apierror "developer-community/backend/common/error"
	"developer-community/backend/internal/api/apiModels"
	"developer-community/backend/internal/services"
	"developer-community/backend/middlewares"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// FeedController handles GET /communities/:id/feed.
type FeedController struct {
	logger       *zap.SugaredLogger
	communitySvc *services.CommunityService
}

// NewFeedController creates a FeedController.
func NewFeedController(communitySvc *services.CommunityService, logger *zap.SugaredLogger) *FeedController {
	return &FeedController{logger: logger, communitySvc: communitySvc}
}

// GetFeed handles GET /communities/:id/feed.
// Query params: cursor (optional, opaque cursor from previous response).
func (ctrl *FeedController) GetFeed(c *gin.Context) {
	ctrl.logger.Debugf("Executing GetFeed")
	communityID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		apierror.Respond(c, apierror.BadRequest("invalid community ID"))
		return
	}

	// Validate the user is authenticated (set by middleware)
	if _, exists := c.Get(middlewares.UserIDKey); !exists {
		apierror.Respond(c, apierror.Unauthorized("authentication required"))
		return
	}

	cursor := c.Query("cursor")

	posts, nextCursor, err := ctrl.communitySvc.FeedPage(c.Request.Context(), communityID, cursor)
	if err != nil {
		apierror.Respond(c, err)
		return
	}

	postResponses := make([]*apiModels.PostResponse, len(posts))
	for i, p := range posts {
		postResponses[i] = apiModels.PostFromDB(p)
	}

	c.JSON(http.StatusOK, apiModels.FeedResponse{
		Posts:      postResponses,
		NextCursor: nextCursor,
	})
}
