package pve

import (
	"context"
	"net/http"
	"net/url"
)

// NodeResource is the flat representation returned by cluster/resources.
// Pointers preserve the difference between an omitted value and a real zero.
type NodeResource struct {
	Node   string   `json:"node"`
	Status string   `json:"status"`
	CPU    *float64 `json:"cpu"`
	MaxCPU *int     `json:"maxcpu"`
	Mem    *int64   `json:"mem"`
	MaxMem *int64   `json:"maxmem"`
}

func (c *Client) ListNodeResources(ctx context.Context, clusterKey string) ([]NodeResource, error) {
	var resources []NodeResource
	if err := c.request(ctx, clusterKey, http.MethodGet, "/cluster/resources", url.Values{"type": {"node"}}, &resources); err != nil {
		return nil, err
	}
	return resources, nil
}

// StorageResource is one node view of a storage. Shared storage normally has
// several rows which describe the same capacity and must not be summed.
type StorageResource struct {
	Storage    string `json:"storage"`
	Node       string `json:"node"`
	PluginType string `json:"plugintype"`
	Shared     int    `json:"shared"`
	Status     string `json:"status"`
	Used       *int64 `json:"disk"`
	Total      *int64 `json:"maxdisk"`
}

func (c *Client) ListStorageResources(ctx context.Context, clusterKey string) ([]StorageResource, error) {
	var resources []StorageResource
	if err := c.request(ctx, clusterKey, http.MethodGet, "/cluster/resources", url.Values{"type": {"storage"}}, &resources); err != nil {
		return nil, err
	}
	return resources, nil
}
