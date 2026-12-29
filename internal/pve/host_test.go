package pve

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/lz-wang/pve-cli/v3/internal/config"
)

func TestDiskAPI(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error(r.Method)
		}
		switch r.URL.Path {
		case "/nodes/n/disks/list":
			if r.URL.Query().Get("include-partitions") != "1" {
				t.Error(r.URL)
			}
			fmt.Fprint(w, `{"data":[{"devpath":"/dev/sda","rpm":"7200","wearout":2},{"devpath":"/dev/sda1","mounted":1,"parent":"/dev/sda"}]}`)
		case "/nodes/n/status":
			fmt.Fprint(w, `{"data":{}}`)
		case "/nodes/n/disks/smart":
			if r.URL.Query().Get("disk") != "/dev/sda" {
				t.Error(r.URL)
			}
			fmt.Fprint(w, `{"data":{"health":"PASSED","type":"ata"}}`)
		default:
			t.Error(r.URL)
		}
	}))
	defer s.Close()
	b, e := NewProxmoxBackend(config.Profile{Endpoint: s.URL, TokenID: "test@pve!cli"}, ClientOptions{TokenSecret: "test"})
	if e != nil {
		t.Fatal(e)
	}
	rows, e := b.(DiskReader).HostDisks(t.Context(), "n", true)
	if e != nil || len(rows) != 2 || rows[1].Parent != "/dev/sda" {
		t.Fatal(rows, e)
	}
	r, e := b.(DiskReader).HostSMART(t.Context(), "n", "/dev/sda")
	if e != nil || r.Health != "PASSED" {
		t.Fatal(r, e)
	}
	if _, e = b.(DiskReader).HostSMART(t.Context(), "n", "/dev/../etc"); e == nil {
		t.Fatal("accepted traversal")
	}
}
