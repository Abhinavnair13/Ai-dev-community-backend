package services

import (
	"context"

	"go.uber.org/zap"

	apierror "developer-community/backend/common/error"
	"developer-community/backend/internal/realtime"
	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/repo/dbmodels"

	"github.com/google/uuid"
)

// NotificationService handles notification reads and delivery.
type NotificationService struct {
	logger    *zap.SugaredLogger
	notifRepo *repo.NotificationRepo
	pubsub    *realtime.PubSub
}

// NewNotificationService creates a NotificationService.
func NewNotificationService(notifRepo *repo.NotificationRepo, pubsub *realtime.PubSub, logger *zap.SugaredLogger) *NotificationService {
	return &NotificationService{logger: logger, notifRepo: notifRepo, pubsub: pubsub}
}

// ListUnread returns all unread notifications for the current user.
func (s *NotificationService) ListUnread(ctx context.Context, userID uuid.UUID) ([]*dbmodels.Notification, error) {
	s.logger.Debugf("Executing ListUnread")
	notifications, err := s.notifRepo.ListUnread(ctx, userID)
	if err != nil {
		return nil, apierror.Internal("failed to fetch notifications")
	}
	return notifications, nil
}

// MarkRead marks a notification as read, enforcing ownership.
func (s *NotificationService) MarkRead(ctx context.Context, notifID, userID uuid.UUID) error {
	s.logger.Debugf("Executing MarkRead")
	if err := s.notifRepo.MarkRead(ctx, notifID, userID); err != nil {
		return apierror.NotFound("notification not found")
	}
	return nil
}
