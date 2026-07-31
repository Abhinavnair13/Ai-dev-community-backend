package routes

import (
	"developer-community/backend/config"
	"developer-community/backend/internal/api/controllers"
	"developer-community/backend/internal/services"
	"developer-community/backend/middlewares"

	"github.com/gin-gonic/gin"
)

// RegisterRoutes wires all controllers to the Gin router.
func RegisterRoutes(
	r *gin.Engine,
	cfg *config.Config,
	authSvc *services.AuthService,
	authCtrl *controllers.AuthController,
	communityCtrl *controllers.CommunityController,
	feedCtrl *controllers.FeedController,
	postCtrl *controllers.PostController,
	searchCtrl *controllers.SearchController,
	relatedCtrl *controllers.RelatedController,
	notifCtrl *controllers.NotificationController,
	streamCtrl *controllers.StreamController,
) {
	// Health check
	r.GET(cfg.Routes.Health, func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })

	// Auth (public)
	auth := r.Group(cfg.Routes.AuthGroup)
	{
		auth.POST(cfg.Routes.Register, authCtrl.Register)
		auth.POST(cfg.Routes.Login, authCtrl.Login)
	}

	// Protected routes require a valid JWT
	api := r.Group(cfg.Routes.ApiGroup)
	api.Use(middlewares.AuthMiddleware(authSvc))
	{
		// Communities
		api.POST(cfg.Routes.Communities, communityCtrl.Create)
		api.GET(cfg.Routes.Communities, communityCtrl.List)
		api.POST(cfg.Routes.JoinCommunity, communityCtrl.Join)
		api.DELETE(cfg.Routes.LeaveCommunity, communityCtrl.Leave)
		api.GET(cfg.Routes.CommunityFeed, feedCtrl.GetFeed)

		// Posts
		api.POST(cfg.Routes.Posts, postCtrl.Create)
		api.DELETE(cfg.Routes.PostDetail, postCtrl.Delete)
		api.GET(cfg.Routes.MyPosts, postCtrl.ListMyPosts)
		api.GET(cfg.Routes.SearchPosts, searchCtrl.Search)
		api.GET(cfg.Routes.RelatedPosts, relatedCtrl.Related)

		// Notifications
		api.GET(cfg.Routes.Notifications, notifCtrl.List)
		api.POST(cfg.Routes.ReadNotification, notifCtrl.MarkRead)
		api.GET(cfg.Routes.Stream, streamCtrl.Stream)
	}
}
