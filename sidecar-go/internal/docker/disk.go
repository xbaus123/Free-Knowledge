package docker

import (
	"context"

	"github.com/moby/moby/client"
)

// BuildCache is the size of Docker's build cache. Lesson builds add to it
// (so rebuilding is fast), but it's shared with everything else built on
// this machine: BuildKit doesn't label cache by project.
type BuildCache struct {
	TotalBytes int64 `json:"totalBytes"`
	// ReclaimableBytes: cache no running build is using, which Prune frees.
	ReclaimableBytes int64 `json:"reclaimableBytes"`
}

// BuildCacheUsage reports the build cache's size.
func (e *Engine) BuildCacheUsage(ctx context.Context) (BuildCache, error) {
	du, err := e.Client.DiskUsage(ctx, client.DiskUsageOptions{BuildCache: true})
	if err != nil {
		return BuildCache{}, err
	}
	return BuildCache{TotalBytes: du.BuildCache.TotalSize, ReclaimableBytes: du.BuildCache.Reclaimable}, nil
}

// PruneBuildCache deletes unused build cache (docker builder prune --all),
// returning the bytes freed. Images and containers aren't touched.
func (e *Engine) PruneBuildCache(ctx context.Context) (uint64, error) {
	r, err := e.Client.BuildCachePrune(ctx, client.BuildCachePruneOptions{All: true})
	if err != nil {
		return 0, err
	}
	return r.Report.SpaceReclaimed, nil
}
