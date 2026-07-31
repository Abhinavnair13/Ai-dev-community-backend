package controllers

import (
	"net/http"

	"go.uber.org/zap"

	apierror "developer-community/backend/common/error"
	appvalidator "developer-community/backend/common/validator"
	"developer-community/backend/internal/api/apiModels"
	"developer-community/backend/internal/services"
	"developer-community/backend/middlewares"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// PostController handles post creation and deletion.
type PostController struct {
	logger  *zap.SugaredLogger
	postSvc *services.PostService
}

// NewPostController creates a PostController.
func NewPostController(postSvc *services.PostService, logger *zap.SugaredLogger) *PostController {
	return &PostController{logger: logger, postSvc: postSvc}
}

// Create handles POST /posts.
// Returns 202 Accepted immediately — classification is async.
func (ctrl *PostController) Create(c *gin.Context) {
	ctrl.logger.Debugf("Executing Create")
	var req apiModels.CreatePostRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Respond(c, apierror.BadRequest(err.Error()))
		return
	}
	if err := appvalidator.Validate(req); err != nil {
		apierror.Respond(c, apierror.BadRequest(err.Error()))
		return
	}

	communityID, err := uuid.Parse(req.CommunityID)
	if err != nil {
		apierror.Respond(c, apierror.BadRequest("invalid community_id"))
		return
	}

	userID, _ := c.Get(middlewares.UserIDKey)
	uid := userID.(uuid.UUID)

	result, err := ctrl.postSvc.CreatePost(c.Request.Context(), communityID, uid, req.Title, req.Body)
	if err != nil {
		apierror.Respond(c, err)
		return
	}

	// 202 Accepted — classification happens asynchronously
	c.JSON(http.StatusAccepted, apiModels.PostFromDB(result.Post))
}

// Delete handles DELETE /posts/:id.
func (ctrl *PostController) Delete(c *gin.Context) {
	ctrl.logger.Debugf("Executing Delete")
	postID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		apierror.Respond(c, apierror.BadRequest("invalid post ID"))
		return
	}

	userID, _ := c.Get(middlewares.UserIDKey)
	uid := userID.(uuid.UUID)

	if err := ctrl.postSvc.DeletePost(c.Request.Context(), postID, uid); err != nil {
		apierror.Respond(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "post deleted"})
}

// ListMyPosts handles GET /posts/me.
func (ctrl *PostController) ListMyPosts(c *gin.Context) {
	ctrl.logger.Debugf("Executing ListMyPosts")
	userID, _ := c.Get(middlewares.UserIDKey)
	uid := userID.(uuid.UUID)

	posts, err := ctrl.postSvc.GetUserPosts(c.Request.Context(), uid)
	if err != nil {
		apierror.Respond(c, err)
		return
	}

	resp := make([]*apiModels.PostResponse, len(posts))
	for i, p := range posts {
		resp[i] = apiModels.PostFromDB(p)
	}

	c.JSON(http.StatusOK, resp)
}
