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

// NotificationController handles notification reads.
type NotificationController struct {
	logger   *zap.SugaredLogger
	notifSvc *services.NotificationService
}

// NewNotificationController creates a NotificationController.
func NewNotificationController(notifSvc *services.NotificationService, logger *zap.SugaredLogger) *NotificationController {
	return &NotificationController{logger: logger, notifSvc: notifSvc}
}

// List handles GET /notifications.
// Supports ?unread=true to filter unread only.
func (ctrl *NotificationController) List(c *gin.Context) {
	ctrl.logger.Debugf("Executing List")
	userID, _ := c.Get(middlewares.UserIDKey)
	uid := userID.(uuid.UUID)

	notifications, err := ctrl.notifSvc.ListUnread(c.Request.Context(), uid)
	if err != nil {
		apierror.Respond(c, err)
		return
	}

	resp := make([]*apiModels.NotificationResponse, len(notifications))
	for i, n := range notifications {
		resp[i] = apiModels.NotificationFromDB(n)
	}

	c.JSON(http.StatusOK, resp)
}

// MarkRead handles POST /notifications/:id/read.
func (ctrl *NotificationController) MarkRead(c *gin.Context) {
	ctrl.logger.Debugf("Executing MarkRead")
	notifID, err := parseUUID(c.Param("id"))
	if err != nil {
		apierror.Respond(c, apierror.BadRequest("invalid notification ID"))
		return
	}

	userID, _ := c.Get(middlewares.UserIDKey)
	uid := userID.(uuid.UUID)

	if err := ctrl.notifSvc.MarkRead(c.Request.Context(), notifID, uid); err != nil {
		apierror.Respond(c, err)
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "notification marked as read"})
}

// parseUUID is a small helper shared across controllers.
func parseUUID(s string) (uuid.UUID, error) {
	return uuid.Parse(s)
}
