package controllers

import (
	"net/http"
	"strconv"

	"go.uber.org/zap"

	apierror "developer-community/backend/common/error"
	"developer-community/backend/internal/api/apiModels"
	"developer-community/backend/internal/services"

	"github.com/gin-gonic/gin"
)

// SearchController handles GET /posts/search.
type SearchController struct {
	logger    *zap.SugaredLogger
	searchSvc *services.SearchService
}

// NewSearchController creates a SearchController.
func NewSearchController(searchSvc *services.SearchService, logger *zap.SugaredLogger) *SearchController {
	return &SearchController{logger: logger, searchSvc: searchSvc}
}

// Search handles GET /posts/search?q=...&limit=10.
func (ctrl *SearchController) Search(c *gin.Context) {
	ctrl.logger.Debugf("Executing Search")
	q := c.Query("q")
	if q == "" {
		apierror.Respond(c, apierror.BadRequest("query parameter 'q' is required"))
		return
	}

	limit := 10
	if l := c.Query("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 && n <= 50 {
			limit = n
		}
	}

	posts, err := ctrl.searchSvc.SemanticSearch(c.Request.Context(), q, limit)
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

// RelatedController handles GET /posts/:id/related.
type RelatedController struct {
	logger    *zap.SugaredLogger
	searchSvc *services.SearchService
}

// NewRelatedController creates a RelatedController.
func NewRelatedController(searchSvc *services.SearchService, logger *zap.SugaredLogger) *RelatedController {
	return &RelatedController{logger: logger, searchSvc: searchSvc}
}

// Related handles GET /posts/:id/related.
func (ctrl *RelatedController) Related(c *gin.Context) {
	ctrl.logger.Debugf("Executing Related")
	postIDStr := c.Param("id")
	postID, err := parseUUID(postIDStr)
	if err != nil {
		apierror.Respond(c, apierror.BadRequest("invalid post ID"))
		return
	}

	limit := 5
	if l := c.Query("limit"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 && n <= 20 {
			limit = n
		}
	}

	posts, err := ctrl.searchSvc.RelatedPosts(c.Request.Context(), postID, limit)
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
