package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"time"

	apierror "developer-community/backend/common/error"
	"developer-community/backend/internal/realtime"
	"developer-community/backend/internal/repo"
	"developer-community/backend/internal/repo/dbmodels"
	"developer-community/backend/internal/services"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
	"go.uber.org/zap"
)

// Classifier is the async worker that picks up pending classification jobs,
// embeds post text, compares against community tag embeddings, and updates
// post status (published/rejected) with a notification.
type Classifier struct {
	postRepo      *repo.PostRepo
	communityRepo *repo.CommunityRepo
	jobRepo       *repo.JobRepo
	notifRepo     *repo.NotificationRepo
	ai            services.AIClient
	pubsub        *realtime.PubSub
	log           *zap.SugaredLogger
	threshold     float64
	maxAttempts   int
	batchSize     int
	pollInterval  time.Duration
	classifyDelay time.Duration
}

// ClassifierConfig holds all tuning parameters for the classifier.
type ClassifierConfig struct {
	Threshold     float64
	MaxAttempts   int
	BatchSize     int
	PollInterval  time.Duration
	ClassifyDelay time.Duration
}

// NewClassifier creates a Classifier worker.
func NewClassifier(
	postRepo *repo.PostRepo,
	communityRepo *repo.CommunityRepo,
	jobRepo *repo.JobRepo,
	notifRepo *repo.NotificationRepo,
	ai services.AIClient,
	pubsub *realtime.PubSub,
	log *zap.SugaredLogger,
	cfg ClassifierConfig,
) *Classifier {
	return &Classifier{
		postRepo:      postRepo,
		communityRepo: communityRepo,
		jobRepo:       jobRepo,
		notifRepo:     notifRepo,
		ai:            ai,
		pubsub:        pubsub,
		log:           log,
		threshold:     cfg.Threshold,
		maxAttempts:   cfg.MaxAttempts,
		batchSize:     cfg.BatchSize,
		pollInterval:  cfg.PollInterval,
		classifyDelay: cfg.ClassifyDelay,
	}
}

// Run starts the poll loop. It blocks until ctx is cancelled.
func (c *Classifier) Run(ctx context.Context) {
	c.log.Infow("classifier worker started",
		"poll_interval", c.pollInterval,
		"threshold", c.threshold,
	)

	ticker := time.NewTicker(c.pollInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			c.log.Infow("classifier worker stopped")
			return
		case <-ticker.C:
			c.processBatch(ctx)
		}
	}
}

// processBatch claims and processes a batch of pending jobs.
func (c *Classifier) processBatch(ctx context.Context) {
	jobs, err := c.jobRepo.ClaimNextPending(ctx, c.batchSize)
	if err != nil {
		c.log.Errorw("failed to claim pending jobs", "error", err)
		return
	}

	for _, job := range jobs {
		jobCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		c.processJob(jobCtx, job)
		cancel()
	}
}

// processJob runs the full classification pipeline for one job.
func (c *Classifier) processJob(ctx context.Context, job *dbmodels.Job) {
	logger := c.log.With("job_id", job.ID.String(), "post_id", job.PostID.String())

	defer func() {
		if r := recover(); r != nil {
			logger.Errorw("panic recovered during job processing", "panic", r)
			c.handleFailure(ctx, job, logger)
		}
	}()

	logger.Infow("processing classification job")

	// Spec: wait 3 seconds before classifying
	select {
	case <-ctx.Done():
		return
	case <-time.After(c.classifyDelay):
	}

	post, err := c.postRepo.GetByID(ctx, job.PostID)
	if err != nil {
		logger.Errorw("failed to fetch post", "error", err)
		c.handleFailure(ctx, job, logger)
		return
	}

	tags, err := c.communityRepo.GetTags(ctx, post.CommunityID)
	if err != nil || len(tags) == 0 {
		// No tags configured → reject (cannot classify)
		reason := "community has no tags configured for classification"
		userMsg := fmt.Sprintf("Your post \"%s\" was rejected: %s", post.Title, reason)
		c.rejectPost(ctx, job, post, reason, userMsg, logger)
		return
	}

	// Embed the post text once (reused for both classification and search)
	embedding, err := c.ai.Embed(ctx, post.Title+" "+post.Body)
	if err != nil {
		logger.Warnw("failed to embed post, retrying in 5s", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
		embedding, err = c.ai.Embed(ctx, post.Title+" "+post.Body)
	}

	if err != nil {
		logger.Warnw("failed to embed post, retrying in 10s", "error", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(10 * time.Second):
		}
		embedding, err = c.ai.Embed(ctx, post.Title+" "+post.Body)
	}

	if err != nil {
		logger.Errorw("failed to embed post after retries", "error", err)

		payload, _ := json.Marshal(map[string]interface{}{
			"id":      uuid.New().String(),
			"post_id": post.ID.String(),
			"message": "The AI classifier is busy right now, will update you about the status of your recent post in a while.",
			"type":    "info",
		})
		if pubErr := c.pubsub.Publish(ctx, post.UserID.String(), string(payload)); pubErr != nil {
			logger.Warnw("failed to publish busy SSE", "error", pubErr)
		}

		c.handleFailure(ctx, job, logger)
		return
	}

	// Cosine similarity against each community tag embedding
	bestTag, bestSim := c.findBestTag(embedding, tags)
	logger.Infow("classification result",
		"best_tag", bestTag.Name,
		"similarity", bestSim,
	)

	if bestSim < c.threshold {
		reason := fmt.Sprintf("post similarity %.2f is below threshold %.2f; closest tag: %s", bestSim, c.threshold, bestTag.Name)

		communityName := "the community"
		if community, err := c.communityRepo.GetByID(ctx, post.CommunityID); err == nil {
			communityName = community.Name
		}

		userMsg := humanReadableRejection(post.Title, communityName, bestTag)
		c.rejectPost(ctx, job, post, reason, userMsg, logger)
		return
	}

	c.publishPost(ctx, job, post, bestTag.Name, pgvector.NewVector(embedding), logger)
}

func humanReadableRejection(postTitle, communityName string, bestTag *dbmodels.CommunityTag) string {
	return fmt.Sprintf("Your post \"%s\" wasn't added to %s — it's closest to \"%s\" topics, but not close enough to publish here.", postTitle, communityName, bestTag.Name)
}

// findBestTag picks the community tag with the highest cosine similarity to the post embedding.
func (c *Classifier) findBestTag(embedding []float32, tags []*dbmodels.CommunityTag) (*dbmodels.CommunityTag, float64) {
	var best *dbmodels.CommunityTag
	bestSim := -1.0

	for _, tag := range tags {
		sim := cosineSimilarity(embedding, tag.Embedding.Slice())
		if sim > bestSim {
			bestSim = sim
			best = tag
		}
	}
	return best, bestSim
}

// cosineSimilarity computes cosine similarity between two float32 vectors.
// Note: pgvector's <=> operator is cosine distance (1 - similarity).
func cosineSimilarity(a, b []float32) float64 {
	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}

	var dot, normA, normB float64
	for i := 0; i < minLen; i++ {
		dot += float64(a[i]) * float64(b[i])
		normA += float64(a[i]) * float64(a[i])
		normB += float64(b[i]) * float64(b[i])
	}
	if normA == 0 || normB == 0 {
		return 0
	}
	return dot / (math.Sqrt(normA) * math.Sqrt(normB))
}

// publishPost marks the post as published and sends a notification.
func (c *Classifier) publishPost(ctx context.Context, job *dbmodels.Job, post *dbmodels.Post, tag string, embedding pgvector.Vector, logger *zap.SugaredLogger) {
	if err := c.postRepo.UpdateStatusPublished(ctx, post.ID, tag, embedding); err != nil {
		logger.Errorw("failed to update post as published", "error", err)
		c.handleFailure(ctx, job, logger)
		return
	}

	_ = apierror.Internal // keep import used
	c.sendNotification(ctx, job, post, fmt.Sprintf("Your post \"%s\" was published with tag #%s!", post.Title, tag), "published", tag, logger)
	_ = c.jobRepo.MarkDone(ctx, job.ID)
}

// rejectPost marks the post as rejected and sends a notification.
func (c *Classifier) rejectPost(ctx context.Context, job *dbmodels.Job, post *dbmodels.Post, reason string, userMessage string, logger *zap.SugaredLogger) {
	if err := c.postRepo.UpdateStatusRejected(ctx, post.ID, reason, userMessage); err != nil {
		logger.Errorw("failed to update post as rejected", "error", err)
		c.handleFailure(ctx, job, logger)
		return
	}
	c.sendNotification(ctx, job, post, userMessage, "rejected", "", logger)
	_ = c.jobRepo.MarkDone(ctx, job.ID)
}

// sendNotification inserts a notification row (idempotent) and publishes to Redis.
func (c *Classifier) sendNotification(ctx context.Context, job *dbmodels.Job, post *dbmodels.Post, message string, status string, tag string, logger *zap.SugaredLogger) {
	// Idempotency: skip if notification already exists for this post
	exists, err := c.notifRepo.ExistsByPostID(ctx, post.ID)
	if err != nil {
		logger.Errorw("failed to check notification existence", "error", err)
		return
	}
	if exists {
		logger.Infow("notification already exists, skipping duplicate", "post_id", post.ID.String())
		return
	}

	postID := post.ID
	notif, err := c.notifRepo.Insert(ctx, &dbmodels.Notification{
		UserID:  post.UserID,
		PostID:  &postID,
		Message: message,
	})
	if err != nil {
		logger.Errorw("failed to insert notification", "error", err)
		return
	}

	// Publish best-effort Redis event — Postgres is source of truth
	payload, _ := json.Marshal(map[string]interface{}{
		"id":      notif.ID.String(),
		"post_id": post.ID.String(),
		"message": message,
		"type":    "post_status",
		"status":  status,
		"tag":     tag,
	})
	if err := c.pubsub.Publish(ctx, post.UserID.String(), string(payload)); err != nil {
		logger.Warnw("failed to publish Redis notification event (non-fatal)", "error", err)
	}
}

// handleFailure increments attempts and either retries or permanently fails the job.
func (c *Classifier) handleFailure(ctx context.Context, job *dbmodels.Job, logger *zap.SugaredLogger) {
	attempts, _ := c.jobRepo.GetAttempts(ctx, job.ID)
	if attempts >= c.maxAttempts {
		logger.Errorw("job exceeded max attempts, marking permanent failure",
			"attempts", attempts, "max", c.maxAttempts)
		_ = c.jobRepo.MarkFailedPermanent(ctx, job.ID)
		return
	}
	logger.Warnw("job failed, will retry", "attempts", attempts+1)
	_ = c.jobRepo.MarkFailed(ctx, job.ID)
}

// getJobID is a helper used in tests.
func getJobID(job *dbmodels.Job) uuid.UUID { return job.ID }
