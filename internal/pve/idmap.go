package pve

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

type identityData struct {
	Custom       []string `json:"custom"`
	Unprivileged bool     `json:"unprivileged"`
	Runtime      []string `json:"runtime,omitempty"`
}

func parseRanges(lines []string) ([]output.MapRange, error) {
	var rows []output.MapRange
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) != 4 || (f[0] != "u" && f[0] != "g") {
			return nil, ErrInvalid
		}
		a, e1 := strconv.ParseUint(f[1], 10, 32)
		b, e2 := strconv.ParseUint(f[2], 10, 32)
		n, e3 := strconv.ParseUint(f[3], 10, 32)
		if e1 != nil || e2 != nil || e3 != nil || n == 0 || a+n > 4294967295 || b+n > 4294967295 {
			return nil, ErrInvalid
		}
		r := output.MapRange{Kind: f[0], Container: int(a), Host: int(b), Count: int(n)}
		for _, x := range rows {
			if x.Kind == r.Kind && ((r.Container < x.Container+x.Count && x.Container < r.Container+r.Count) || (r.Host < x.Host+x.Count && x.Host < r.Host+r.Count)) {
				return nil, ErrInvalid
			}
		}
		rows = append(rows, r)
	}
	slices.SortFunc(rows, func(a, b output.MapRange) int {
		return cmp.Or(strings.Compare(a.Kind, b.Kind), cmp.Compare(a.Container, b.Container))
	})
	return rows, nil
}

func mapped(rows []output.MapRange, kind string, id int) *output.MappedID {
	if id < 0 {
		return nil
	}
	r := &output.MappedID{Container: id}
	for _, x := range rows {
		if x.Kind == kind && id >= x.Container && id-x.Container < x.Count {
			host := x.Host + (id - x.Container)
			r.Mapped = true
			r.Host = &host
			break
		}
	}
	return r
}

func (h Host) IDMap(ctx context.Context, id, uid, gid int) (output.IDMapping, identityData, error) {
	var d identityData
	r := output.IDMapping{VMID: id, Source: "custom", Runtime: "stopped"}
	if err := h.call(ctx, "identity", id, &d, false); err != nil {
		return r, d, err
	}
	if d.Custom == nil {
		return r, d, fmt.Errorf("%w: missing mapping configuration", ErrUnavailable)
	}
	r.Unprivileged = d.Unprivileged
	lines := d.Custom
	if len(lines) == 0 {
		lines = []string{"u 0 0 4294967295", "g 0 0 4294967295"}
		r.Source = "identity"
		if d.Unprivileged {
			lines = []string{"u 0 100000 65536", "g 0 100000 65536"}
			r.Source = "default"
		}
	}
	var err error
	r.Ranges, err = parseRanges(lines)
	if err != nil {
		return r, d, fmt.Errorf("%w: invalid custom map", ErrConflict)
	}
	if d.Runtime != nil {
		r.RuntimeRanges, err = parseRanges(d.Runtime)
		if err != nil {
			return r, d, ErrUnavailable
		}
		r.Runtime = "match"
		if !slices.Equal(r.Ranges, r.RuntimeRanges) {
			r.Runtime = "mismatch"
		}
	}
	r.UID = mapped(r.Ranges, "u", uid)
	r.GID = mapped(r.Ranges, "g", gid)
	return r, d, nil
}

func (h Host) owner(ctx context.Context, id, uid, gid int) (int, int, identityData, error) {
	m, d, err := h.IDMap(ctx, id, uid, gid)
	if err != nil {
		return 0, 0, d, err
	}
	if m.Runtime == "mismatch" || m.UID == nil || m.GID == nil || !m.UID.Mapped || !m.GID.Mapped {
		return 0, 0, d, fmt.Errorf("%w: unmapped IDs or runtime map mismatch", ErrConflict)
	}
	return *m.UID.Host, *m.GID.Host, d, nil
}
