// stream.go adapts Redis Streams (consumer groups + XAUTOCLAIM) to the task dispatch protocol.
// Redis is a delivery channel only: task state, retries and terminal decisions live in async_tasks.
package tasks

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// StreamMessage is one entry read from a consumer group.
type StreamMessage struct {
	ID     string
	Values map[string]string
}

// StreamStore is the delivery channel used by the dispatcher and the consumer runner.
type StreamStore interface {
	EnsureGroup(ctx context.Context, stream, group string) error
	Add(ctx context.Context, stream string, values map[string]any) (string, error)
	Read(ctx context.Context, stream, group, consumer string, count int64, block time.Duration) ([]StreamMessage, error)
	Ack(ctx context.Context, stream, group string, ids ...string) error
	ClaimStale(ctx context.Context, stream, group, consumer string, minIdle time.Duration, count int64) ([]StreamMessage, error)
	Len(ctx context.Context, stream string) (int64, error)
	Ping(ctx context.Context) error
	Close() error
}

// RedisStreamStore is the production StreamStore backed by go-redis.
type RedisStreamStore struct {
	client    *redis.Client
	keyPrefix string
}

// NewRedisStreamStore parses a redis:// or rediss:// URL and opens a client.
func NewRedisStreamStore(dsn, keyPrefix string, maxRetries int) (*RedisStreamStore, error) {
	opts, err := redis.ParseURL(strings.TrimSpace(dsn))
	if err != nil {
		return nil, fmt.Errorf("tasks: parse redis dsn: %w", err)
	}
	if maxRetries > 0 {
		opts.MaxRetries = maxRetries
	}
	return &RedisStreamStore{client: redis.NewClient(opts), keyPrefix: strings.TrimSuffix(keyPrefix, ":")}, nil
}

// Stream returns the stream key for a queue.
func (s *RedisStreamStore) Stream(queue string) string {
	return s.keyPrefix + ":task:stream:" + queue
}

// Group returns the consumer group shared by every worker of one deployment.
func (s *RedisStreamStore) Group(queue string) string {
	return s.keyPrefix + ":task:group:" + queue
}

// DeadLetter returns the dead-letter stream key for a queue.
func (s *RedisStreamStore) DeadLetter(queue string) string {
	return s.keyPrefix + ":task:dlq:" + queue
}

// EnsureGroup creates the consumer group (and stream) when absent; BUSYGROUP is not an error.
func (s *RedisStreamStore) EnsureGroup(ctx context.Context, stream, group string) error {
	err := s.client.XGroupCreateMkStream(ctx, stream, group, "0").Err()
	if err != nil && strings.Contains(err.Error(), "BUSYGROUP") {
		return nil
	}
	return err
}

// Add appends a message to the stream.
func (s *RedisStreamStore) Add(ctx context.Context, stream string, values map[string]any) (string, error) {
	return s.client.XAdd(ctx, &redis.XAddArgs{Stream: stream, Values: values}).Result()
}

// Read blocks for new group messages (">") up to block.
func (s *RedisStreamStore) Read(ctx context.Context, stream, group, consumer string, count int64, block time.Duration) ([]StreamMessage, error) {
	streams, err := s.client.XReadGroup(ctx, &redis.XReadGroupArgs{
		Group: group, Consumer: consumer,
		Streams: []string{stream, ">"}, Count: count, Block: block,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return flattenStreams(streams), nil
}

// ClaimStale transfers messages idle longer than minIdle to consumer.
func (s *RedisStreamStore) ClaimStale(ctx context.Context, stream, group, consumer string, minIdle time.Duration, count int64) ([]StreamMessage, error) {
	messages, _, err := s.client.XAutoClaim(ctx, &redis.XAutoClaimArgs{
		Stream: stream, Group: group, Consumer: consumer,
		MinIdle: minIdle, Start: "0-0", Count: count,
	}).Result()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]StreamMessage, 0, len(messages))
	for _, m := range messages {
		out = append(out, toStreamMessage(m))
	}
	return out, nil
}

// Ack acknowledges processed message ids.
func (s *RedisStreamStore) Ack(ctx context.Context, stream, group string, ids ...string) error {
	if len(ids) == 0 {
		return nil
	}
	return s.client.XAck(ctx, stream, group, ids...).Err()
}

// Len reports the stream length (backlog metric).
func (s *RedisStreamStore) Len(ctx context.Context, stream string) (int64, error) {
	return s.client.XLen(ctx, stream).Result()
}

// Ping verifies Redis connectivity (readiness).
func (s *RedisStreamStore) Ping(ctx context.Context) error {
	return s.client.Ping(ctx).Err()
}

// Close releases the client.
func (s *RedisStreamStore) Close() error {
	return s.client.Close()
}

func flattenStreams(streams []redis.XStream) []StreamMessage {
	var out []StreamMessage
	for _, stream := range streams {
		for _, m := range stream.Messages {
			out = append(out, toStreamMessage(m))
		}
	}
	return out
}

func toStreamMessage(m redis.XMessage) StreamMessage {
	values := make(map[string]string, len(m.Values))
	for k, v := range m.Values {
		if s, ok := v.(string); ok {
			values[k] = s
		} else {
			values[k] = fmt.Sprint(v)
		}
	}
	return StreamMessage{ID: m.ID, Values: values}
}
