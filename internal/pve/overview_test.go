package pve

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/NetUnion/pve-manage/internal/config"
)

func TestClusterOverviewResourceParsing(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api2/json/cluster/resources":
			switch r.URL.Query().Get("type") {
			case "node":
				_, _ = io.WriteString(w, `{"data":[{"node":"pve1","status":"online","cpu":0.125,"maxcpu":8,"mem":1073741824,"maxmem":4294967296},{"node":"pve2","status":"offline"}]}`)
			case "storage":
				_, _ = io.WriteString(w, `{"data":[{"storage":"ceph","node":"pve1","plugintype":"rbd","shared":1,"status":"available","disk":100,"maxdisk":200},{"storage":"local","node":"pve2","plugintype":"dir","shared":0,"status":"unknown"}]}`)
			default:
				http.Error(w, "wrong type", http.StatusBadRequest)
			}
		case "/api2/json/nodes/pve1/status":
			_, _ = io.WriteString(w, `{"data":{"status":"online","cpuinfo":{"model":"AMD EPYC 9654","cpus":96},"memory":{"used":123,"total":456}}}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewClient(slog.New(slog.NewTextHandler(io.Discard, nil)), config.TokenFile{Cluster: map[string]config.ClusterToken{
		"lab": {Site: server.URL, Token: "root@pam!test=secret"},
	}})

	nodes, err := client.ListNodeResources(t.Context(), "lab")
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 2 || nodes[0].CPU == nil || *nodes[0].CPU != 0.125 || nodes[0].MaxCPU == nil || *nodes[0].MaxCPU != 8 ||
		nodes[0].Mem == nil || *nodes[0].Mem != 1073741824 || nodes[0].MaxMem == nil || *nodes[0].MaxMem != 4294967296 {
		t.Fatalf("flat node resources parsed incorrectly: %+v", nodes)
	}
	if nodes[1].CPU != nil || nodes[1].MaxCPU != nil || nodes[1].Mem != nil || nodes[1].MaxMem != nil {
		t.Fatalf("missing offline fields became zero: %+v", nodes[1])
	}

	storages, err := client.ListStorageResources(t.Context(), "lab")
	if err != nil {
		t.Fatal(err)
	}
	if len(storages) != 2 || storages[0].Storage != "ceph" || storages[0].Shared != 1 || storages[0].Used == nil || *storages[0].Used != 100 || storages[0].Total == nil || *storages[0].Total != 200 {
		t.Fatalf("storage resources parsed incorrectly: %+v", storages)
	}
	if storages[1].Used != nil || storages[1].Total != nil {
		t.Fatalf("missing storage capacities became zero: %+v", storages[1])
	}

	status, err := client.GetNodeStatus(t.Context(), "lab", "pve1")
	if err != nil {
		t.Fatal(err)
	}
	if status.CPUInfo.Model != "AMD EPYC 9654" || status.CPUInfo.CPUs != 96 || status.Memory.Used != 123 || status.Memory.Total != 456 {
		t.Fatalf("nested node status parsed incorrectly: %+v", status)
	}
	if status.CPU != 0 || status.MaxCPU != 0 || status.Mem != 0 || status.MaxMem != 0 {
		t.Fatal(fmt.Sprintf("nested fields unexpectedly copied to flat fields: %+v", status))
	}
}
