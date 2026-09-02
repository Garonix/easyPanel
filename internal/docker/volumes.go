package docker

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/volume"
)

type VolumeItem struct {
	Name       string            `json:"name"`
	Driver     string            `json:"driver"`
	Mountpoint string            `json:"mountpoint"`
	CreatedAt  string            `json:"createdAt"`
	Labels     map[string]string `json:"labels"`
	Scope      string            `json:"scope"`
	Size       int64             `json:"size"`
	SizeMB     float64           `json:"sizeMb"`
	InUse      bool              `json:"inUse"`
	Containers []string          `json:"containers"`
	StackName  string            `json:"stackName"`
	Dangling   bool              `json:"dangling"`
}

func (m *DockerManager) GetVolumes() ([]VolumeItem, error) {
	if m.cli == nil {
		return nil, fmt.Errorf("docker client not available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	rawVols, err := m.cli.VolumeList(ctx, volume.ListOptions{})
	if err != nil {
		return nil, err
	}

	// Fetch official dangling status from Docker engine
	danglingFilters := filters.NewArgs()
	danglingFilters.Add("dangling", "true")
	danglingSet := make(map[string]bool)
	if dv, err := m.cli.VolumeList(ctx, volume.ListOptions{Filters: danglingFilters}); err == nil {
		for _, v := range dv.Volumes {
			danglingSet[v.Name] = true
		}
	}

	// Scan container mounts to see volume references
	containers, _ := m.cli.ContainerList(ctx, container.ListOptions{All: true})
	volContainers := make(map[string][]string)
	volStacks := make(map[string]string)

	for _, c := range containers {
		cName := ""
		if len(c.Names) > 0 {
			cName = strings.TrimPrefix(c.Names[0], "/")
		}
		proj := c.Labels["com.docker.compose.project"]

		for _, mnt := range c.Mounts {
			volName := mnt.Name
			if volName == "" && mnt.Source != "" {
				// Handle mounts where source points to /var/lib/docker/volumes/<volName>/_data
				if idx := strings.Index(mnt.Source, "/volumes/"); idx != -1 {
					sub := mnt.Source[idx+len("/volumes/"):]
					if slashIdx := strings.Index(sub, "/"); slashIdx != -1 {
						volName = sub[:slashIdx]
					} else {
						volName = sub
					}
				}
			}

			if volName != "" {
				// avoid duplicates
				existing := false
				for _, existName := range volContainers[volName] {
					if existName == cName {
						existing = true
						break
					}
				}
				if !existing {
					volContainers[volName] = append(volContainers[volName], cName)
				}
				if proj != "" && volStacks[volName] == "" {
					volStacks[volName] = proj
				}
			}
		}
	}

	// Try to get volume sizes from disk usage
	volSizes := make(map[string]int64)
	if du, err := m.cli.DiskUsage(ctx, types.DiskUsageOptions{}); err == nil {
		for _, v := range du.Volumes {
			if v.UsageData.Size > 0 {
				volSizes[v.Name] = v.UsageData.Size
			}
		}
	}

	var list []VolumeItem
	for _, v := range rawVols.Volumes {
		cntrs := volContainers[v.Name]
		inUse := len(cntrs) > 0
		stack := volStacks[v.Name]
		if stack == "" && v.Labels != nil {
			stack = v.Labels["com.docker.compose.project"]
		}

		sizeBytes := volSizes[v.Name]
		sizeMB := float64(sizeBytes) / (1024 * 1024)

		isDangling := danglingSet[v.Name] || !inUse

		list = append(list, VolumeItem{
			Name:       v.Name,
			Driver:     v.Driver,
			Mountpoint: v.Mountpoint,
			CreatedAt:  v.CreatedAt,
			Labels:     v.Labels,
			Scope:      v.Scope,
			Size:       sizeBytes,
			SizeMB:     sizeMB,
			InUse:      inUse,
			Containers: cntrs,
			StackName:  stack,
			Dangling:   isDangling,
		})
	}

	return list, nil
}

func (m *DockerManager) RemoveVolume(name string, force bool) error {
	if m.cli == nil {
		return fmt.Errorf("docker client not available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	return m.cli.VolumeRemove(ctx, name, force)
}

func (m *DockerManager) PruneVolumes() (int, uint64, error) {
	if m.cli == nil {
		return 0, 0, fmt.Errorf("docker client not available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	report, err := m.cli.VolumesPrune(ctx, filters.NewArgs())
	if err != nil {
		return 0, 0, err
	}

	return len(report.VolumesDeleted), report.SpaceReclaimed, nil
}
