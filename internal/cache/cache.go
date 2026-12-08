// Package cache provides the optional authorization decision cache.
package cache

import (
	"context"
	"errors"
	"time"

	"github.com/redis/go-redis/v9"
)

type Store interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
}

// ErrUnsupported is returned by stores that cannot serve a capability, such
// as fixed-window counting on the no-op store.
var ErrUnsupported = errors.New("cache: unsupported operation")

// Counter is implemented by stores that can atomically count hits of a key
// within a TTL window. It is intentionally separate from Store so the
// authorization cache and the rate limiter can share one Redis connection
// without forcing in-memory implementations to grow counters.
type Counter interface {
	// Incr adds one to key and returns the new value, applying ttl to the key
	// (typically only when it is created) so windows expire on their own.
	Incr(ctx context.Context, key string, ttl time.Duration) (int64, error)
}

type Noop struct{}

func (Noop) Get(context.Context, string) ([]byte, bool, error)        { return nil, false, nil }
func (Noop) Set(context.Context, string, []byte, time.Duration) error { return nil }

func (Noop) Incr(context.Context, string, time.Duration) (int64, error) {
	return 0, ErrUnsupported
}

type Redis struct {
	client *redis.Client
}

func NewRedis(url string) (*Redis, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	client := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, err
	}
	return &Redis{client: client}, nil
}

func (r *Redis) Get(ctx context.Context, key string) ([]byte, bool, error) {
	value, err := r.client.Get(ctx, key).Bytes()
	if err == redis.Nil {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return value, true, nil
}

func (r *Redis) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	return r.client.Set(ctx, key, value, ttl).Err()
}

// Incr implements Counter with INCR + EXPIRE NX in a single transaction so a
// fresh window key always gets its TTL and concurrent callers cannot skip it.
func (r *Redis) Incr(ctx context.Context, key string, ttl time.Duration) (int64, error) {
	pipe := r.client.TxPipeline()
	incr := pipe.Incr(ctx, key)
	pipe.ExpireNX(ctx, key, ttl)
	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}
	return incr.Val(), nil
}

func (r *Redis) Close() error { return r.client.Close() }
