package apierror

import (
	"database/sql"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// APIError represents a structured API error with an HTTP status code.
type APIError struct {
	Code    int    `json:"-"`
	Message string `json:"error"`
}

func (e *APIError) Error() string { return e.Message }

// Predefined constructors for common error types.

func NotFound(msg string) *APIError {
	return &APIError{Code: http.StatusNotFound, Message: msg}
}

func BadRequest(msg string) *APIError {
	return &APIError{Code: http.StatusBadRequest, Message: msg}
}

func Unauthorized(msg string) *APIError {
	return &APIError{Code: http.StatusUnauthorized, Message: msg}
}

func Forbidden(msg string) *APIError {
	return &APIError{Code: http.StatusForbidden, Message: msg}
}

func Internal(msg string) *APIError {
	return &APIError{Code: http.StatusInternalServerError, Message: msg}
}

func Conflict(msg string) *APIError {
	return &APIError{Code: http.StatusConflict, Message: msg}
}

// Respond writes the appropriate JSON error response to the Gin context.
// It maps sql.ErrNoRows to 404 automatically.
func Respond(c *gin.Context, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		c.JSON(http.StatusNotFound, gin.H{"error": "resource not found"})
		return
	}

	var apiErr *APIError
	if errors.As(err, &apiErr) {
		c.JSON(apiErr.Code, apiErr)
		return
	}

	c.JSON(http.StatusInternalServerError, gin.H{"error": "internal server error"})
}
