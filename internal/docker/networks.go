package docker

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/filters"
	"github.com/docker/docker/api/types/network"
)

type NetworkItem struct {
	ID         string                 `json:"id"`
	ShortID    string                 `json:"shortId"`
	Name       string                 `json:"name"`
	Driver     string                 `json:"driver"`
	Scope      string                 `json:"scope"`
	Internal   bool                   `json:"internal"`
	Attachable bool                   `json:"attachable"`
	IPAM       NetworkIPAM            `json:"ipam"`
	Containers []NetworkContainerInfo `json:"containers"`
	IsSystem   bool                   `json:"isSystem"`
}

type NetworkIPAM struct {
	Subnet  string `json:"subnet"`
	Gateway string `json:"gateway"`
}

type NetworkContainerInfo struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	IPv4Address string `json:"ipv4"`
	IPv6Address string `json:"ipv6"`
	MacAddress  string `json:"mac"`
}

func (m *DockerManager) GetNetworks() ([]NetworkItem, error) {
	if m.cli == nil {
		return nil, fmt.Errorf("docker client not available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	rawNets, err := m.cli.NetworkList(ctx, network.ListOptions{})
	if err != nil {
		return nil, err
	}

	// Build container network mappings from ContainerList
	netContainersByID := make(map[string][]NetworkContainerInfo)
	netContainersByName := make(map[string][]NetworkContainerInfo)

	if containers, err := m.cli.ContainerList(ctx, container.ListOptions{All: true}); err == nil {
		for _, c := range containers {
			cName := ""
			if len(c.Names) > 0 {
				cName = strings.TrimPrefix(c.Names[0], "/")
			}
			cShort := c.ID
			if len(cShort) > 12 {
				cShort = cShort[:12]
			}

			if c.NetworkSettings != nil {
				for netName, ep := range c.NetworkSettings.Networks {
					info := NetworkContainerInfo{
						ID:          cShort,
						Name:        cName,
						IPv4Address: ep.IPAddress,
						IPv6Address: ep.GlobalIPv6Address,
						MacAddress:  ep.MacAddress,
					}
					if ep.NetworkID != "" {
						netContainersByID[ep.NetworkID] = append(netContainersByID[ep.NetworkID], info)
					}
					if netName != "" {
						netContainersByName[netName] = append(netContainersByName[netName], info)
					}
				}
			}
		}
	}

	systemNets := map[string]bool{
		"bridge": true,
		"host":   true,
		"none":   true,
	}

	var list []NetworkItem
	for _, n := range rawNets {
		shortID := n.ID
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}

		var ipam NetworkIPAM
		if len(n.IPAM.Config) > 0 {
			ipam.Subnet = n.IPAM.Config[0].Subnet
			ipam.Gateway = n.IPAM.Config[0].Gateway
		}

		// Retrieve mapped containers by ID or by Name
		containers := netContainersByID[n.ID]
		if len(containers) == 0 {
			containers = netContainersByName[n.Name]
		}
		if containers == nil {
			containers = []NetworkContainerInfo{}
		}

		isSys := systemNets[strings.ToLower(n.Name)]

		list = append(list, NetworkItem{
			ID:         n.ID,
			ShortID:    shortID,
			Name:       n.Name,
			Driver:     n.Driver,
			Scope:      n.Scope,
			Internal:   n.Internal,
			Attachable: n.Attachable,
			IPAM:       ipam,
			Containers: containers,
			IsSystem:   isSys,
		})
	}

	// Sort: Custom networks first (with containers first), and system networks at the bottom (bridge -> host -> none)
	sortOrder := map[string]int{"bridge": 1, "host": 2, "none": 3}
	for i := 0; i < len(list); i++ {
		for j := i + 1; j < len(list); j++ {
			swap := false
			if list[i].IsSystem != list[j].IsSystem {
				// System network should go to the bottom
				swap = list[i].IsSystem && !list[j].IsSystem
			} else if list[i].IsSystem && list[j].IsSystem {
				ordI := sortOrder[strings.ToLower(list[i].Name)]
				if ordI == 0 {
					ordI = 99
				}
				ordJ := sortOrder[strings.ToLower(list[j].Name)]
				if ordJ == 0 {
					ordJ = 99
				}
				swap = ordI > ordJ
			} else {
				if len(list[i].Containers) != len(list[j].Containers) {
					swap = len(list[i].Containers) < len(list[j].Containers)
				} else {
					swap = list[i].Name > list[j].Name
				}
			}
			if swap {
				list[i], list[j] = list[j], list[i]
			}
		}
	}

	return list, nil
}

func (m *DockerManager) RemoveNetwork(id string) error {
	if m.cli == nil {
		return fmt.Errorf("docker client not available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	return m.cli.NetworkRemove(ctx, id)
}

func (m *DockerManager) PruneNetworks() (int, error) {
	if m.cli == nil {
		return 0, fmt.Errorf("docker client not available")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	report, err := m.cli.NetworksPrune(ctx, filters.NewArgs())
	if err != nil {
		return 0, err
	}

	return len(report.NetworksDeleted), nil
}
