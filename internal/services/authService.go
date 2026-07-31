package services

import (
	"context"
	"fmt"
	"time"

	"go.uber.org/zap"

	apierror "developer-community/backend/common/error"
	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/repo/dbmodels"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

// AuthService handles user registration and login.
type AuthService struct {
	logger    *zap.SugaredLogger
	userRepo  *repo.UserRepo
	jwtSecret string
	jwtExpiry time.Duration
}

// NewAuthService creates a new AuthService.
func NewAuthService(userRepo *repo.UserRepo, jwtSecret string, jwtExpiryHours int, logger *zap.SugaredLogger) *AuthService {
	return &AuthService{logger: logger,
		userRepo:  userRepo,
		jwtSecret: jwtSecret,
		jwtExpiry: time.Duration(jwtExpiryHours) * time.Hour,
	}
}

// RegisterResult contains the newly created user and their JWT token.
type RegisterResult struct {
	User  *dbmodels.User
	Token string
}

// Register creates a new user and returns a JWT token.
func (s *AuthService) Register(ctx context.Context, username, email, password string) (*RegisterResult, error) {
	s.logger.Debugf("Executing Register")
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, apierror.Internal("failed to hash password")
	}

	user, err := s.userRepo.Insert(ctx, &dbmodels.User{
		Username:     username,
		Email:        email,
		PasswordHash: string(hash),
	})
	if err != nil {
		// Detect unique constraint violation (duplicate email/username)
		return nil, mapPgError(err)
	}

	token, err := s.generateToken(user.ID)
	if err != nil {
		return nil, apierror.Internal("failed to generate token")
	}

	return &RegisterResult{User: user, Token: token}, nil
}

// LoginResult contains the authenticated user and their JWT token.
type LoginResult struct {
	User  *dbmodels.User
	Token string
}

// Login validates credentials and returns a JWT token.
func (s *AuthService) Login(ctx context.Context, email, password string) (*LoginResult, error) {
	s.logger.Debugf("Executing Login")
	user, err := s.userRepo.GetByEmail(ctx, email)
	if err != nil {
		return nil, apierror.Unauthorized("invalid email or password")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, apierror.Unauthorized("invalid email or password")
	}

	token, err := s.generateToken(user.ID)
	if err != nil {
		return nil, apierror.Internal("failed to generate token")
	}

	return &LoginResult{User: user, Token: token}, nil
}

// generateToken creates a signed JWT for the given user ID.
func (s *AuthService) generateToken(userID uuid.UUID) (string, error) {
	s.logger.Debugf("Executing generateToken")
	claims := jwt.MapClaims{
		"sub": userID.String(),
		"exp": time.Now().Add(s.jwtExpiry).Unix(),
		"iat": time.Now().Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.jwtSecret))
}

// ValidateToken parses and validates a JWT, returning the user ID.
func (s *AuthService) ValidateToken(tokenStr string) (uuid.UUID, error) {
	s.logger.Debugf("Executing ValidateToken")
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return []byte(s.jwtSecret), nil
	})
	if err != nil || !token.Valid {
		return uuid.Nil, apierror.Unauthorized("invalid or expired token")
	}

	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return uuid.Nil, apierror.Unauthorized("invalid token claims")
	}

	sub, ok := claims["sub"].(string)
	if !ok {
		return uuid.Nil, apierror.Unauthorized("invalid token subject")
	}

	userID, err := uuid.Parse(sub)
	if err != nil {
		return uuid.Nil, apierror.Unauthorized("invalid user ID in token")
	}

	return userID, nil
}

// mapPgError converts postgres unique constraint violations into API errors.
func mapPgError(err error) error {
	if err == nil {
		return nil
	}
	// lib/pq error code 23505 = unique_violation
	if isPgUniqueViolation(err) {
		return apierror.Conflict("username or email already exists")
	}
	return apierror.Internal("database error")
}

func isPgUniqueViolation(err error) bool {
	type pqError interface {
		Code() string
	}
	// Check for pq.Error Code
	if e, ok := err.(interface{ Get(byte) string }); ok {
		return e.Get('C') == "23505"
	}
	return false
}
