package pve

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/ssh"
)

type hostFixture struct {
	writes       int
	fs           output.Filesystem
	cfg          map[string]any
	lose, ignore bool
}

func (f *hostFixture) Run(_ context.Context, in io.Reader, _, _ io.Writer, cmd string, args ...string) (ssh.Result, error) {
	if cmd != "python3" || len(args) != 6 || args[3] != "pve1" {
		return ssh.Result{}, errors.New("invalid transport")
	}
	program, _ := io.ReadAll(in)
	if string(program) != hostProgram {
		return ssh.Result{}, ErrInvalid
	}
	var v any = true
	switch args[4] {
	case "stat":
		v = f.fs
	case "identity":
		v = identityData{Custom: []string{}, Unprivileged: true}
	case "directory":
		var a dirMutation
		if e := json.Unmarshal([]byte(args[5]), &a); e != nil {
			return ssh.Result{}, e
		}
		f.writes++
		f.fs.Exists = true
		f.fs.UID = a.UID
		f.fs.GID = a.GID
		f.fs.Mode = a.Mode
	case "bind":
		f.writes++
		var a bindMutation
		if e := json.Unmarshal([]byte(args[5]), &a); e != nil {
			return ssh.Result{}, e
		}
		if a.Digest != f.cfg["digest"] {
			return ssh.Result{ExitCode: 43}, nil
		}
		if f.lose {
			return ssh.Result{}, io.EOF
		}
		if !f.ignore {
			if a.Value == "" {
				delete(f.cfg, a.Slot)
			} else {
				f.cfg[a.Slot] = a.Value
			}
		}
	case "preflight", "runtime":
	default:
		return ssh.Result{}, ErrInvalid
	}
	b, _ := json.Marshal(v)
	return ssh.Result{Stdout: string(b)}, nil
}

func fixtureHost() (Host, *hostFixture) {
	f := &hostFixture{cfg: map[string]any{"digest": strings.Repeat("a", 40)}, fs: output.Filesystem{MountID: 4, Inode: 2, Exists: true, Mountpoint: "/mnt/test", ResolvedParent: "/mnt/test", Kind: "directory", Mode: "0755"}}
	return Host{Node: "pve1", Binding: "pve1", Runner: f}, f
}

func acceptChange(output.ChangePlan) error { return nil }

func TestBindFlow(t *testing.T) {
	h, f := fixtureHost()
	svc, _ := newVerifyService(t, &fakeGuest{row: output.GuestRow{VMID: 101, Node: h.Node, Kind: "lxc"}}, &verifyingBackend{fakeBackend: &fakeBackend{}, config: f.cfg}, false)
	o := BindOptions{Action: "add", Mount: "/mnt/test", Source: "/mnt/test/app", Target: "/data", DryRun: true}
	apply := func(status string) (output.ChangePlan, error) {
		return h.Bind(t.Context(), svc, 101, status, f.cfg, o, acceptChange)
	}
	if p, e := apply("running"); e != nil || p.Applicable || !p.Changed || f.writes != 0 {
		t.Fatal(p, e)
	}
	o.DryRun = false
	if _, e := apply("running"); !errors.Is(e, ErrConflict) || f.writes != 0 {
		t.Fatal(e)
	}
	if p, e := apply("stopped"); e != nil || p.Status != "succeeded" || f.cfg["mp0"] != "/mnt/test/app,mp=/data,backup=0" {
		t.Fatal(p, e)
	}
	if _, e := apply("stopped"); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	ro := true
	o = BindOptions{Action: "set", Mount: "/mnt/test", Slot: "mp0", ReadOnly: &ro}
	if p, e := apply("stopped"); e != nil || !Mountpoints(101, f.cfg)[0].ReadOnly {
		t.Fatal(p, e)
	}
	o = BindOptions{Action: "remove", Slot: "mp0"}
	for _, lost := range []bool{true, false} {
		f.lose = lost
		f.ignore = true
		n := f.writes
		if p, e := apply("stopped"); !errors.Is(e, ErrUncertain) || p.Status != "unknown" || f.writes != n+1 {
			t.Fatal(p, e)
		}
	}
	f.ignore = false
	if p, e := apply("stopped"); e != nil || len(Mountpoints(101, f.cfg)) != 0 {
		t.Fatal(p, e)
	}
}

func TestHostDirectoryGuards(t *testing.T) {
	h, f := fixtureHost()
	f.fs.Exists = false
	o := DirOptions{Path: "/mnt/test/app", Mount: "/mnt/test", Mode: "0700", VMID: 101, UID: 1500, GID: 1500, Create: true, DryRun: true}
	run := func() (output.ChangePlan, error) { return h.Directory(t.Context(), o, acceptChange) }
	if p, e := run(); e != nil || p.Changes[0].After != 101500 || f.writes > 0 {
		t.Fatal(p, e)
	}
	o.DryRun = false
	for _, bad := range []string{"/mnt/test/../etc", "/etc/app", "/mnt/test", "/mnt/test/a,b", "/mnt/test/a;id", "relative"} {
		b := o
		b.Path = bad
		if _, e := h.Directory(t.Context(), b, acceptChange); e == nil {
			t.Fatal(bad)
		}
	}
	f.fs.IsRootFilesystem = true
	if _, e := run(); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	f.fs.IsRootFilesystem = false
	o.UUID = "wrong"
	if _, e := run(); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	o.UUID = ""
	if _, e := h.Directory(t.Context(), o, nil); e == nil || f.writes != 0 {
		t.Fatal(e)
	}
	if p, e := run(); e != nil || p.Status != "succeeded" || f.fs.UID != 101500 {
		t.Fatal(p, e)
	}
	if p, e := run(); e != nil || p.Status != "unchanged" || f.writes != 1 {
		t.Fatal(p, e)
	}
	o.Mode = "0750"
	if _, e := run(); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	o.Create = false
	if p, e := run(); e != nil || p.Status != "succeeded" || f.writes != 2 {
		t.Fatal(p, e)
	}
	h.Binding = "other"
	if _, e := run(); e == nil {
		t.Fatal("wrong node")
	}
}

func TestCustomRanges(t *testing.T) {
	rows, e := parseRanges([]string{"u 0 100000 1000", "u 1000 1000 1", "g 0 200000 65536"})
	if e != nil || *mapped(rows, "u", 1000).Host != 1000 || *mapped(rows, "g", 1000).Host != 201000 || mapped(rows, "u", 1001).Mapped {
		t.Fatal(rows, e)
	}
	for _, bad := range []string{"u 0 5 8", "u 9 2 1", "g 0 0 0", "x 0 0 1", "u 0 4294967295 1"} {
		if _, e := parseRanges([]string{"u 0 0 3", bad}); e == nil {
			t.Fatal(bad)
		}
	}
}

func TestMountSelection(t *testing.T) {
	cfg := map[string]any{"mp0": "pool:disk,mp=/cache,backup=1", "mp2": "/dev/sda1,mp=/disk", "mp3": "unknown"}
	if freeSlot(cfg) != "mp1" {
		t.Fatal(cfg)
	}
	ms := Mountpoints(1, cfg)
	if ms[0].Backup != "included" || ms[1].Type != "device" || ms[2].Type != "unknown" {
		t.Fatal(ms)
	}
	for i := 0; i < 256; i++ {
		cfg[fmt.Sprintf("mp%d", i)] = "pool:vol,mp=/vol"
	}
	if freeSlot(cfg) != "" {
		t.Fatal("no free slot")
	}
	if _, e := bindValue(1, cfg, BindOptions{Action: "remove", Slot: "mp0"}); e == nil {
		t.Fatal("removed volume")
	}
}

func TestMountHealth(t *testing.T) {
	h, f := fixtureHost()
	f.fs.UID = 100101
	f.fs.GID = 100102
	f.fs.Mode = "0700"
	ms := Mountpoints(100, map[string]any{"mp0": "volume=/mnt/test/app,mp=/data"})
	o := MountExpect{Running: true, Onboot: true, UID: 101, GID: 102, Mount: "/mnt/test"}
	rows, e := h.CheckMounts(t.Context(), ms, o)
	if e != nil || rows[len(rows)-1].Check != "RUNTIME" || rows[len(rows)-1].Status != "PASS" {
		t.Fatal(rows, e)
	}
	f.fs.IsRootFilesystem = true
	if _, e = h.CheckMounts(t.Context(), ms, o); !errors.Is(e, ErrTaskFailed) {
		t.Fatal(e)
	}
	if f.writes > 0 {
		t.Fatal(f.writes)
	}
}

func TestBindHintOnlyForHostPaths(t *testing.T) {
	for _, value := range []string{"/mnt/test/app,mp=/data", "pool:disk,mp=/data"} {
		guest := &fakeGuest{row: output.GuestRow{VMID: 101, Node: "pve1", Kind: "lxc"}, configErr: ErrPermissionDenied}
		svc, _ := newVerifyService(t, guest, &verifyingBackend{fakeBackend: &fakeBackend{}}, false)
		e := svc.Config(t.Context(), 101, "pve1", map[string]string{"mp0": value})
		if !errors.Is(e, ErrPermissionDenied) || strings.Contains(e.Error(), "root@pam") != strings.HasPrefix(value, "/") {
			t.Fatal(e)
		}
	}
}

func TestNamedBindOutsideArchive(t *testing.T) {
	findings := backupConfigFindings(map[string]any{"mp1": "volume=/mnt/data/app,mp=/app,backup=1"})
	if len(findings) != 1 || !strings.Contains(findings[0], "outside archive") {
		t.Fatal(findings)
	}
}
