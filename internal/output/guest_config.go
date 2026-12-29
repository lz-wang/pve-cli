package output

import (
	"io"
	"sort"
)

type GuestConfig struct {
	Resource string         `json:"resource" yaml:"resource"`
	VMID     int            `json:"vmid" yaml:"vmid"`
	Node     string         `json:"node" yaml:"node"`
	Config   map[string]any `json:"config" yaml:"config"`
}

func WriteGuestConfig(w io.Writer, format string, result GuestConfig) error {
	return Write(w, format, result, func(w io.Writer) error {
		keys := make([]string, 0, len(result.Config))
		for k := range result.Config {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		t := grid("KEY", "VALUE")
		for _, k := range keys {
			t.row(k, result.Config[k])
		}
		return t.print(w, "settings", "VALUE")
	})
}
