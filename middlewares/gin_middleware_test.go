package middlewares_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"developer-community/backend/internal/services"
	"developer-community/backend/middlewares"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func TestAuthMiddleware(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := zap.NewNop().Sugar()
	jwtSecret := "testsecret"
	
	// AuthService doesn't use the db in ValidateToken, so we can pass nil for UserRepo.
	authService := services.NewAuthService(nil, jwtSecret, 1, logger)

	// Helper to generate a valid token
	validUserID := uuid.New()
	// Using a hack to generate token since generateToken is unexported
	// Actually we can just hit a route that does not exist or we can manually create a token.
	// Since generateToken is unexported, let's create a token using the same logic.
	
	validToken, err := createTestToken(validUserID, jwtSecret, time.Hour)
	assert.NoError(t, err)

	expiredToken, err := createTestToken(validUserID, jwtSecret, -time.Hour)
	assert.NoError(t, err)

	tests := []struct {
		name           string
		setupRequest   func(req *http.Request)
		expectedStatus int
	}{
		{
			name: "Success - valid token in header",
			setupRequest: func(req *http.Request) {
				req.Header.Set("Authorization", "Bearer "+validToken)
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "Success - valid token in query param",
			setupRequest: func(req *http.Request) {
				q := req.URL.Query()
				q.Add("token", validToken)
				req.URL.RawQuery = q.Encode()
			},
			expectedStatus: http.StatusOK,
		},
		{
			name: "Failure - missing token",
			setupRequest: func(req *http.Request) {
				// no token
			},
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name: "Failure - expired token",
			setupRequest: func(req *http.Request) {
				req.Header.Set("Authorization", "Bearer "+expiredToken)
			},
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name: "Failure - invalid token",
			setupRequest: func(req *http.Request) {
				req.Header.Set("Authorization", "Bearer invalidtoken")
			},
			expectedStatus: http.StatusUnauthorized,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := gin.New()
			r.Use(middlewares.AuthMiddleware(authService))
			r.GET("/test", func(c *gin.Context) {
				userID, exists := c.Get(middlewares.UserIDKey)
				assert.True(t, exists)
				assert.Equal(t, validUserID, userID)
				c.Status(http.StatusOK)
			})

			req, _ := http.NewRequest(http.MethodGet, "/test", nil)
			tt.setupRequest(req)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			assert.Equal(t, tt.expectedStatus, w.Code)
		})
	}
}

// createTestToken creates a signed JWT for testing purposes.
func createTestToken(userID uuid.UUID, secret string, expiry time.Duration) (string, error) {
	claims := jwt.MapClaims{
		"sub": userID.String(),
		"exp": time.Now().Add(expiry).Unix(),
		"iat": time.Now().Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}
