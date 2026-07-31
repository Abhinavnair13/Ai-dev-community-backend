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

// CommunityController handles community management and membership endpoints.
type CommunityController struct {
	logger       *zap.SugaredLogger
	communitySvc *services.CommunityService
}

// NewCommunityController creates a CommunityController.
func NewCommunityController(communitySvc *services.CommunityService, logger *zap.SugaredLogger) *CommunityController {
	return &CommunityController{logger: logger, communitySvc: communitySvc}
}

// Create handles POST /communities.
func (ctrl *CommunityController) Create(c *gin.Context) {
	ctrl.logger.Debugf("Executing Create")
	var req apiModels.CreateCommunityRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Respond(c, apierror.BadRequest(err.Error()))
		return
	}
	if err := appvalidator.Validate(req); err != nil {
		apierror.Respond(c, apierror.BadRequest(err.Error()))
		return
	}

	community, err := ctrl.communitySvc.CreateCommunity(c.Request.Context(), req.Name, req.Description)
	if err != nil {
		apierror.Respond(c, err)
		return
	}

	c.JSON(http.StatusCreated, apiModels.CommunityFromDB(community, true)) // They just created it, we can assume joined, or we can just say false since they don't auto-join on create. Let's say false since backend doesn't auto-join.
}

// List handles GET /communities.
func (ctrl *CommunityController) List(c *gin.Context) {
	ctrl.logger.Debugf("Executing List")
	
	userID, _ := c.Get(middlewares.UserIDKey)
	uid := userID.(uuid.UUID)

	communities, joinedIDs, err := ctrl.communitySvc.ListCommunities(c.Request.Context(), uid)
	if err != nil {
		apierror.Respond(c, err)
		return
	}

	resp := make([]*apiModels.CommunityResponse, len(communities))
	for i, comm := range communities {
		isJoined := joinedIDs[comm.ID]
		resp[i] = apiModels.CommunityFromDB(comm, isJoined)
	}

	c.JSON(http.StatusOK, resp)
}

// Join handles POST /communities/:id/join.
func (ctrl *CommunityController) Join(c *gin.Context) {
	ctrl.logger.Debugf("Executing Join")
	communityID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		apierror.Respond(c, apierror.BadRequest("invalid community ID"))
		return
	}

	userID, _ := c.Get(middlewares.UserIDKey)
	uid := userID.(uuid.UUID)

	if err := ctrl.communitySvc.JoinCommunity(c.Request.Context(), uid, communityID); err != nil {
		apierror.Respond(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "joined community successfully"})
}

// Leave handles DELETE /communities/:id/leave.
func (ctrl *CommunityController) Leave(c *gin.Context) {
	ctrl.logger.Debugf("Executing Leave")
	communityID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		apierror.Respond(c, apierror.BadRequest("invalid community ID"))
		return
	}

	userID, _ := c.Get(middlewares.UserIDKey)
	uid := userID.(uuid.UUID)

	if err := ctrl.communitySvc.LeaveCommunity(c.Request.Context(), uid, communityID); err != nil {
		apierror.Respond(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "left community successfully"})
}
