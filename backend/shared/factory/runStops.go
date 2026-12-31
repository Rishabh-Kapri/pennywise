package factory

import (
	redisAdapter "github.com/Rishabh-Kapri/pennywise/backend/shared/adapters/redis"
	goredis "github.com/redis/go-redis/v9"
)

// NewRunStops carries a chat's Stop from the API to cipher over Redis.
func NewRunStops(client goredis.UniversalClient) redisAdapter.RunStops {
	return redisAdapter.NewRunStops(client)
}
