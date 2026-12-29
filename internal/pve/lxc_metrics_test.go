package pve

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

func TestLXCStatusMetrics(t *testing.T) {
	b := contractBackend(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected %s", r.Method)
		}
		switch r.URL.Path {
		case "/nodes/n/lxc":
			fmt.Fprint(w, `{"data":[{"vmid":"101","name":"web","cpus":2,"cpu":0.125,"mem":1073741824,"maxmem":2147483648,"status":"running"},{"vmid":102,"cpus":2},{"vmid":103,"cpus":2,"mem":0,"cpu":0}]}`)
		case "/cluster/resources":
			fmt.Fprint(w, `{"data":[{"type":"lxc","vmid":101,"name":"web","node":"n"}]}`)
		case "/nodes/n/lxc/101/status/current":
			fmt.Fprint(w, `{"data":{"name":"web","cpus":2,"cpu":0.125,"mem":1073741824,"maxmem":2147483648,"status":"running"}}`)
		default:
			t.Errorf("unexpected request %s", r.URL)
			w.WriteHeader(404)
		}
	})
	ctx := context.Background()
	rows, err := b.LXCs(ctx, "n")
	if err != nil || len(rows) != 3 || rows[0].Mem != 1<<30 || rows[0].CPU != .125 || rows[0].Node != "n" || rows[0].VMID != 101 || rows[0].MaxMem != 2<<30 || !rows[1].MemMissing || !rows[1].CPUMissing || rows[2].MemMissing || rows[2].CPUMissing {
		t.Fatalf("%+v %v", rows, err)
	}
	for _, desc := range []bool{true, false} {
		sorted, e := QueryGuests(rows, "", "", "cpu", desc)
		if e != nil || sorted[2].VMID != 102 {
			t.Fatalf("%v %v", sorted, e)
		}
	}
	svc := NewLXCService(b, TaskRunner{}, nil, false)
	for _, node := range []string{"n", ""} {
		row, e := svc.Get(ctx, 101, node)
		if e != nil || row != rows[0] {
			t.Fatalf("%+v %v", row, e)
		}
	}
}
