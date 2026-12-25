package services

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

// scanBatch is how many keys InvalidatePattern asks Redis to look at per round trip.
const scanBatch = 100

// CacheService wraps a Redis client with convenience methods for cache operations.
type CacheService struct {
	client *redis.Client
}

// NewCacheService creates a new CacheService backed by the given Redis client.
func NewCacheService(client *redis.Client) *CacheService {
	return &CacheService{client: client}
}

// Remember returns the value cached under key, or calls load and caches its result for ttl.
// hit reports whether the value came from the cache. Redis errors are logged and never
// returned: the database can answer every read, so a cache outage only makes reads slower.
func Remember[T any](ctx context.Context, s *CacheService, key string, ttl time.Duration, load func() (T, error)) (value T, hit bool, err error) {
	cached, err := s.client.Get(ctx, key).Bytes()
	if err == nil {
		err = json.Unmarshal(cached, &value)
	}
	if err == nil {
		return value, true, nil
	}
	if !errors.Is(err, redis.Nil) {
		log.Printf("cache read %s: %v", key, err)
	}

	value, err = load()
	if err != nil {
		return value, false, err
	}

	encoded, err := json.Marshal(value)
	if err == nil {
		err = s.client.Set(ctx, key, encoded, ttl).Err()
	}
	if err != nil {
		log.Printf("cache write %s: %v", key, err)
	}
	return value, false, nil
}

// InvalidatePattern removes all keys matching the given glob pattern.
// Uses SCAN internally to avoid blocking the Redis server on large key spaces.
func (s *CacheService) InvalidatePattern(ctx context.Context, pattern string) error {
	var cursor uint64
	for {
		keys, next, err := s.client.Scan(ctx, cursor, pattern, scanBatch).Result()
		if err != nil {
			return err
		}
		if len(keys) > 0 {
			if err := s.client.Del(ctx, keys...).Err(); err != nil {
				return err
			}
		}
		if next == 0 {
			return nil
		}
		cursor = next
	}
}
