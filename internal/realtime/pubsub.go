package realtime

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

const userChannelPattern = "user:%s:events"

// PubSub provides Redis Pub/Sub helpers for live notification delivery.
type PubSub struct {
	rdb *redis.Client
}

// NewPubSub creates a PubSub helper backed by the given Redis client.
func NewPubSub(rdb *redis.Client) *PubSub {
	return &PubSub{rdb: rdb}
}

// Publish sends a best-effort event to the user's Redis channel.
// The worker calls this after writing the notification row to Postgres.
// Postgres is the source of truth — a dropped Pub/Sub message is non-fatal.
func (p *PubSub) Publish(ctx context.Context, userID, payload string) error {
	channel := fmt.Sprintf(userChannelPattern, userID)
	return p.rdb.Publish(ctx, channel, payload).Err()
}

// Subscribe subscribes to a user's event channel and returns a *redis.PubSub.
// The caller is responsible for calling Close() when the subscription ends.
func (p *PubSub) Subscribe(ctx context.Context, userID string) *redis.PubSub {
	channel := fmt.Sprintf(userChannelPattern, userID)
	return p.rdb.Subscribe(ctx, channel)
}
