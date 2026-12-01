package api

import (
	"testing"

	"github.com/NetUnion/pve-manage/internal/config"
)

func TestChoosePlacementNodeWithRestrictedStorage(t *testing.T) {
	server := &Server{}
	storage := config.StorageClass{Node: []string{"pve14"}}

	node, err := server.choosePlacementNode(t.Context(), nil, "test", config.CPUClass{
		Node: []string{"pve11", "pve14"},
	}, storage, 1, 1, []byte(`{"node":"pve11"}`))
	if err != nil || node != "pve14" {
		t.Fatalf("choosePlacementNode returned (%q, %v), want pve14", node, err)
	}

	_, err = server.choosePlacementNode(t.Context(), nil, "test", config.CPUClass{
		Node: []string{"pve11"},
	}, storage, 1, 1, []byte(`{"node":"pve11"}`))
	if err == nil {
		t.Fatal("choosePlacementNode accepted incompatible CPU and storage nodes")
	}
}
