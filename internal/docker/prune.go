package docker

import (
	"context"
	"fmt"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/filters"
)

type DockerDiskUsage struct {
	ImagesTotalSize    int64 `json:"imagesTotalSize"`
	ImagesReclaimable  int64 `json:"imagesReclaimable"`
	ImagesCount        int   `json:"imagesCount"`
	VolumesTotalSize   int64 `json:"volumesTotalSize"`
	VolumesReclaimable int64 `json:"volumesReclaimable"`
	VolumesCount       int   `json:"volumesCount"`
	ContainersSize     int64 `json:"containersSize"`
	ContainersCount    int   `json:"containersCount"`
	BuildCacheSize     int64 `json:"buildCacheSize"`
	BuildCacheCount    int   `json:"buildCacheCount"`
	TotalSize          int64 `json:"totalSize"`
	TotalReclaimable   int64 `json:"totalReclaimable"`
}

type SystemPruneResult struct {
	ContainersDeleted []string `json:"containersDeleted"`
	ImagesDeleted     int      `json:"imagesDeleted"`
	VolumesDeleted    int      `json:"volumesDeleted"`
	NetworksDeleted   int      `json:"networksDeleted"`
	SpaceReclaimed    uint64   `json:"spaceReclaimed"`
}

func (m *DockerManager) GetDiskUsage() (*DockerDiskUsage, error) {
	if m.cli == nil {
		return nil, fmt.Errorf("docker client not available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	du, err := m.cli.DiskUsage(ctx, types.DiskUsageOptions{})
	if err != nil {
		return nil, err
	}

	res := &DockerDiskUsage{}

	// Images
	for _, img := range du.Images {
		res.ImagesTotalSize += img.Size
		res.ImagesCount++
		if img.Containers == 0 {
			res.ImagesReclaimable += img.Size
		}
	}

	// Containers
	for _, c := range du.Containers {
		res.ContainersSize += c.SizeRw
		res.ContainersCount++
	}

	// Volumes
	for _, v := range du.Volumes {
		res.VolumesTotalSize += v.UsageData.Size
		res.VolumesCount++
		if v.UsageData.RefCount == 0 {
			res.VolumesReclaimable += v.UsageData.Size
		}
	}

	// Build cache
	for _, b := range du.BuildCache {
		res.BuildCacheSize += b.Size
		res.BuildCacheCount++
	}

	res.TotalSize = res.ImagesTotalSize + res.ContainersSize + res.VolumesTotalSize + res.BuildCacheSize
	res.TotalReclaimable = res.ImagesReclaimable + res.VolumesReclaimable + res.BuildCacheSize

	return res, nil
}

func (m *DockerManager) SystemPrune(allImages bool, pruneVolumes bool) (*SystemPruneResult, error) {
	if m.cli == nil {
		return nil, fmt.Errorf("docker client not available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	result := &SystemPruneResult{}

	// 1. Containers Prune (stopped containers)
	if cRep, err := m.cli.ContainersPrune(ctx, filters.NewArgs()); err == nil {
		result.ContainersDeleted = cRep.ContainersDeleted
		result.SpaceReclaimed += cRep.SpaceReclaimed
	}

	// 2. Images Prune
	imgFilter := filters.NewArgs()
	if !allImages {
		imgFilter.Add("dangling", "true")
	}
	if iRep, err := m.cli.ImagesPrune(ctx, imgFilter); err == nil {
		result.ImagesDeleted = len(iRep.ImagesDeleted)
		result.SpaceReclaimed += iRep.SpaceReclaimed
	}

	// 3. Volumes Prune (if requested)
	if pruneVolumes {
		if vRep, err := m.cli.VolumesPrune(ctx, filters.NewArgs()); err == nil {
			result.VolumesDeleted = len(vRep.VolumesDeleted)
			result.SpaceReclaimed += vRep.SpaceReclaimed
		}
	}

	// 4. Networks Prune
	if nRep, err := m.cli.NetworksPrune(ctx, filters.NewArgs()); err == nil {
		result.NetworksDeleted = len(nRep.NetworksDeleted)
	}

	// 5. Build cache Prune
	if bRep, err := m.cli.BuildCachePrune(ctx, types.BuildCachePruneOptions{All: true}); err == nil {
		result.SpaceReclaimed += bRep.SpaceReclaimed
	}

	return result, nil
}
