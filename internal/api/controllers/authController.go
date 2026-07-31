package controllers

import (
	"net/http"

	"go.uber.org/zap"

	apierror "developer-community/backend/common/error"
	appvalidator "developer-community/backend/common/validator"
	"developer-community/backend/internal/api/apiModels"
	"developer-community/backend/internal/services"

	"github.com/gin-gonic/gin"
)

// AuthController handles user registration and login.
type AuthController struct {
	logger  *zap.SugaredLogger
	authSvc *services.AuthService
}

// NewAuthController creates an AuthController.
func NewAuthController(authSvc *services.AuthService, logger *zap.SugaredLogger) *AuthController {
	return &AuthController{logger: logger, authSvc: authSvc}
}

// Register handles POST /auth/register.
func (ctrl *AuthController) Register(c *gin.Context) {
	ctrl.logger.Debugf("Executing Register")
	var req apiModels.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Respond(c, apierror.BadRequest(err.Error()))
		return
	}
	if err := appvalidator.Validate(req); err != nil {
		apierror.Respond(c, apierror.BadRequest(err.Error()))
		return
	}

	result, err := ctrl.authSvc.Register(c.Request.Context(), req.Username, req.Email, req.Password)
	if err != nil {
		apierror.Respond(c, err)
		return
	}

	c.JSON(http.StatusCreated, apiModels.AuthResponse{
		Token:    result.Token,
		UserID:   result.User.ID,
		Username: result.User.Username,
		Email:    result.User.Email,
	})
}

// Login handles POST /auth/login.
func (ctrl *AuthController) Login(c *gin.Context) {
	ctrl.logger.Debug("Executing Login")
	var req apiModels.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		apierror.Respond(c, apierror.BadRequest(err.Error()))
		return
	}

	result, err := ctrl.authSvc.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		apierror.Respond(c, err)
		return
	}

	c.JSON(http.StatusOK, apiModels.AuthResponse{
		Token:    result.Token,
		UserID:   result.User.ID,
		Username: result.User.Username,
		Email:    result.User.Email,
	})
}
