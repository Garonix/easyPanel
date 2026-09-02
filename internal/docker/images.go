package docker

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/image"
)

type ImageItem struct {
	ID          string   `json:"id"`
	ShortID     string   `json:"shortId"`
	RepoTags    []string `json:"repoTags"`
	RepoDigests []string `json:"repoDigests"`
	PrimaryTag  string   `json:"primaryTag"`
	Size        int64    `json:"size"`
	SizeMB      float64  `json:"sizeMb"`
	Created     int64    `json:"created"`
	Containers  int64    `json:"containers"`
	InUse       bool     `json:"inUse"`
	Dangling    bool     `json:"dangling"`
}

func (m *DockerManager) GetImages() ([]ImageItem, error) {
	if m.cli == nil {
		return nil, fmt.Errorf("docker client not available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	rawImages, err := m.cli.ImageList(ctx, image.ListOptions{All: true})
	if err != nil {
		return nil, err
	}

	// Check which images are in use by containers
	containers, _ := m.cli.ContainerList(ctx, container.ListOptions{All: true})
	usedImages := make(map[string]int64)
	for _, c := range containers {
		usedImages[c.ImageID]++
		usedImages[c.Image]++
	}

	var list []ImageItem
	for _, img := range rawImages {
		shortID := img.ID
		if strings.HasPrefix(shortID, "sha256:") {
			shortID = shortID[7:]
		}
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}

		primaryTag := "<none>:<none>"
		dangling := false
		if len(img.RepoTags) > 0 && img.RepoTags[0] != "<none>:<none>" {
			primaryTag = img.RepoTags[0]
		} else {
			dangling = true
		}

		useCount := usedImages[img.ID]
		if useCount == 0 && len(img.RepoTags) > 0 {
			for _, tag := range img.RepoTags {
				if c := usedImages[tag]; c > 0 {
					useCount += c
				}
			}
		}

		sizeMB := float64(img.Size) / (1024 * 1024)

		list = append(list, ImageItem{
			ID:          img.ID,
			ShortID:     shortID,
			RepoTags:    img.RepoTags,
			RepoDigests: img.RepoDigests,
			PrimaryTag:  primaryTag,
			Size:        img.Size,
			SizeMB:      sizeMB,
			Created:     img.Created,
			Containers:  img.Containers,
			InUse:       useCount > 0,
			Dangling:    dangling,
		})
	}

	return list, nil
}

func (m *DockerManager) RemoveImage(id string, force bool) error {
	if m.cli == nil {
		return fmt.Errorf("docker client not available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	_, err := m.cli.ImageRemove(ctx, id, image.RemoveOptions{
		Force:         force,
		PruneChildren: true,
	})
	return err
}

func (m *DockerManager) PullImage(imageName string) (io.ReadCloser, error) {
	if m.cli == nil {
		return nil, fmt.Errorf("docker client not available")
	}

	ctx := context.Background()
	return m.cli.ImagePull(ctx, imageName, image.PullOptions{})
}

func (m *DockerManager) PruneImages(all bool) (int, uint64, error) {
	if m.cli == nil {
		return 0, 0, fmt.Errorf("docker client not available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	f := filters.NewArgs()
	if !all {
		f.Add("dangling", "true")
	}

	report, err := m.cli.ImagesPrune(ctx, f)
	if err != nil {
		return 0, 0, err
	}

	return len(report.ImagesDeleted), report.SpaceReclaimed, nil
}
