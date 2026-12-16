package internal

import "errors"

// ShardCheckpoint represents a single shard checkpoint entry shared internally
// between package sls and package consumerLibrary.
type ShardCheckpoint struct {
	ShardID    int
	CheckPoint string
	UpdateTime int64
	Consumer   string
}

// GetCheckpointWithShardFunc queries a single shard checkpoint from SLS.
// Returns (nil, nil) if no checkpoint entry exists for shardID.
type GetCheckpointWithShardFunc func(client interface{}, project, logstore, cgName string, shardID int) (*ShardCheckpoint, error)

var getCheckpointWithShard GetCheckpointWithShardFunc

// RegisterGetCheckpointWithShard registers the root sls package implementation.
func RegisterGetCheckpointWithShard(fn GetCheckpointWithShardFunc) {
	getCheckpointWithShard = fn
}

// GetCheckpointWithShard invokes the registered root sls implementation.
func GetCheckpointWithShard(client interface{}, project, logstore, cgName string, shardID int) (*ShardCheckpoint, error) {
	if getCheckpointWithShard == nil {
		return nil, errors.New("internal GetCheckpointWithShard is not registered")
	}
	return getCheckpointWithShard(client, project, logstore, cgName, shardID)
}
