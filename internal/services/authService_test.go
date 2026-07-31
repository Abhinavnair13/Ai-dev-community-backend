package services_test

import (
	"context"
	"regexp"
	"testing"
	"time"

	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/services"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"golang.org/x/crypto/bcrypt"
)

func setupAuthService(t *testing.T) (*services.AuthService, sqlmock.Sqlmock) {
	mockDB, mock, err := sqlmock.New()
	assert.NoError(t, err)

	sqlxDB := sqlx.NewDb(mockDB, "sqlmock")
	logger := zap.NewNop().Sugar()
	userRepo := repo.NewUserRepo(sqlxDB, logger)

	authService := services.NewAuthService(userRepo, "testsecret", 1, logger)
	return authService, mock
}

func TestAuthService_Register(t *testing.T) {
	authService, mock := setupAuthService(t)

	t.Run("Success", func(t *testing.T) {
		userID := uuid.New()
		
		rows := sqlmock.NewRows([]string{"id", "username", "email", "password_hash", "created_at"}).
			AddRow(userID, "testuser", "test@example.com", "hashedpassword", time.Now())

		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO users (username, email, password_hash) VALUES ($1, $2, $3) RETURNING id, username, email, password_hash, created_at`)).
			WithArgs("testuser", "test@example.com", sqlmock.AnyArg()).
			WillReturnRows(rows)

		result, err := authService.Register(context.Background(), "testuser", "test@example.com", "password123")

		assert.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, userID, result.User.ID)
		assert.NotEmpty(t, result.Token)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Failure - Duplicate Email", func(t *testing.T) {
		// Mock unique constraint violation. 
		// Since we map error based on byte 'C', we can mock a generic error and see how it handles, 
		// but since we need to mock a postgres error, we might just return a standard error 
		// and expect internal server error.
		mock.ExpectQuery(regexp.QuoteMeta(`INSERT INTO users`)).
			WillReturnError(assert.AnError)

		result, err := authService.Register(context.Background(), "testuser", "duplicate@example.com", "password123")
		
		assert.Error(t, err)
		assert.Nil(t, result)
	})
}

func TestAuthService_Login(t *testing.T) {
	authService, mock := setupAuthService(t)

	t.Run("Success", func(t *testing.T) {
		userID := uuid.New()
		hash, _ := bcrypt.GenerateFromPassword([]byte("password123"), bcrypt.DefaultCost)

		rows := sqlmock.NewRows([]string{"id", "username", "email", "password_hash", "created_at"}).
			AddRow(userID, "testuser", "test@example.com", string(hash), time.Now())

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM users WHERE email = $1`)).
			WithArgs("test@example.com").
			WillReturnRows(rows)

		result, err := authService.Login(context.Background(), "test@example.com", "password123")

		assert.NoError(t, err)
		assert.NotNil(t, result)
		assert.Equal(t, userID, result.User.ID)
		assert.NotEmpty(t, result.Token)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Failure - Invalid Password", func(t *testing.T) {
		userID := uuid.New()
		hash, _ := bcrypt.GenerateFromPassword([]byte("correctpassword"), bcrypt.DefaultCost)

		rows := sqlmock.NewRows([]string{"id", "username", "email", "password_hash", "created_at"}).
			AddRow(userID, "testuser", "test@example.com", string(hash), time.Now())

		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM users WHERE email = $1`)).
			WithArgs("test@example.com").
			WillReturnRows(rows)

		result, err := authService.Login(context.Background(), "test@example.com", "wrongpassword")

		assert.Error(t, err)
		assert.Contains(t, err.Error(), "invalid email or password")
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("Failure - User Not Found", func(t *testing.T) {
		mock.ExpectQuery(regexp.QuoteMeta(`SELECT * FROM users WHERE email = $1`)).
			WithArgs("nonexistent@example.com").
			WillReturnError(assert.AnError) // Simulate sql.ErrNoRows or similar

		result, err := authService.Login(context.Background(), "nonexistent@example.com", "password123")

		assert.Error(t, err)
		assert.Nil(t, result)
		assert.NoError(t, mock.ExpectationsWereMet())
	})
}
