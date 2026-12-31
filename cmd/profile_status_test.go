package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/lz-wang/pve-cli/v3/internal/config"
	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/pve"
)

func TestStatusProfileSelection(t *testing.T) {
	path := writeTwoProfileConfig(t)
	backend := &commandBackend{
		nodes:    []output.NodeRow{{Name: "n1", Status: "online", Mem: 1 << 30, MaxMem: 2 << 30, Uptime: 3660}},
		vms:      map[string][]output.GuestRow{"n1": {{Kind: "vm", Status: "running"}}},
		storages: map[string][]output.StorageRow{"n1": {{Node: "n1", Storage: "local", Enabled: true, Active: true, Used: 81 << 30, Total: 100 << 30, UsedFraction: .81}}},
	}
	for _, flags := range [][]string{{"--all-profiles"}, {"--profiles", "pve8845,n150,n150", "-o", "table"}} {
		args := append([]string{"pve", "--config", path, "status"}, flags...)
		got := runOfflineCommand(t, args, backend)
		if strings.Contains(got, "complete=") || strings.Contains(got, "\x1b") || strings.Count(got, "NODES ") != 1 ||
			strings.Count(got, "GUESTS ") != 1 || strings.Count(got, "BACKUPS ") != 1 || strings.Count(got, "STORAGE ─") != 1 {
			t.Fatalf("unexpected status headings for %q:\n%s", flags, got)
		}
		fields := strings.Join(strings.Fields(got), " ")
		for _, want := range []string{
			"n150 n1 online 0% 1.0 / 2.0 50% 1h 1m pve8845 n1 online",
			"n150 1 1 0 1 0 0 - pve8845 1 1 0 1 0 0 -",
			"PROFILE NODE STORAGE CAPACITY (GiB) USED STATUS",
			"n150 n1 local 81.0 / 100.0 81% active pve8845 n1 local 81.0 / 100.0 81% active",
		} {
			if !strings.Contains(fields, want) {
				t.Errorf("missing %q in:\n%s", want, got)
			}
		}
	}
	selected := runOfflineCommand(t, []string{"pve", "--config", path, "status", "--profiles", "n150"}, backend)
	if !strings.HasPrefix(selected, "NODES ") || strings.Contains(selected, "pve8845") {
		t.Fatalf("wrong profile selection:\n%s", selected)
	}
	single := runOfflineCommand(t, []string{"pve", "--config", path, "--profile", "n150", "status"}, backend)
	if !strings.HasPrefix(single, "NODES ") || strings.Contains(single, "PROFILE") || !strings.Contains(single, "1.0 / 2.0") || !strings.Contains(single, "1h 1m") || !strings.Contains(single, "BACKUPS") {
		t.Fatalf("unexpected single-profile output:\n%s", single)
	}
	if !strings.Contains(strings.Join(strings.Fields(single), " "), "NODE STORAGE CAPACITY (GiB) USED STATUS n1 local 81.0 / 100.0 81% active") {
		t.Fatalf("missing single-profile storage capacity:\n%s", single)
	}
}

func TestStatusProfilesKeepPartialResults(t *testing.T) {
	path := writeTwoProfileConfig(t)
	for _, format := range []string{"table", "json", "yaml"} {
		t.Run(format, func(t *testing.T) {
			var out bytes.Buffer
			deps := Dependencies{Stdout: &out, Stderr: &bytes.Buffer{}, BackendFactory: func(profile config.Profile, _ pve.ClientOptions) (pve.Backend, error) {
				if strings.Contains(profile.Endpoint, "pve8845") {
					return nil, errors.New("connection timeout")
				}
				return &commandBackend{
					nodes:      []output.NodeRow{{Name: "host", Status: "online"}},
					storages:   map[string][]output.StorageRow{"host": {{Node: "host", Storage: "local", Enabled: true, Active: true, Content: "backup"}}},
					backupErrs: map[string]error{"host/local": errors.New("denied")},
				}, nil
			}}
			err := RunWithDependencies([]string{"pve", "--config", path, "status", "--all-profiles", "-o", format}, "test", deps)
			if err == nil || ExitCode(err) == 0 {
				t.Fatalf("expected nonzero exit for incomplete report:\n%s", out.String())
			}
			if format == "table" {
				fields := strings.Join(strings.Fields(out.String()), " ")
				for _, want := range []string{"! 1 partial, 1 failed", "n150 PARTIAL backup: list backups on host/local: denied", "pve8845 FAILED connection timeout", "n150 0 0 0 0 0 - -", "pve8845 - - - - - - -", "n150 host local - - active"} {
					if !strings.Contains(fields, want) {
						t.Errorf("missing %q in:\n%s", want, out.String())
					}
				}
				return
			}
			var report struct {
				Complete bool
				Results  []struct {
					Profile  string
					Complete bool
					Data     *output.StatusReport
					Error    string
				}
			}
			decode := json.Unmarshal
			if format == "yaml" {
				decode = yaml.Unmarshal
			}
			if err := decode(out.Bytes(), &report); err != nil || report.Complete || len(report.Results) != 2 {
				t.Fatalf("invalid %s report: %v\n%s", format, err, out.String())
			}
			a, b := report.Results[0], report.Results[1]
			if a.Profile != "n150" || a.Complete || a.Data == nil || a.Data.Complete || len(a.Data.ComponentErrors["backup"]) != 1 || a.Data.Nodes.Online != 1 ||
				b.Profile != "pve8845" || b.Complete || b.Data != nil || b.Error != "connection timeout" {
				t.Fatalf("unexpected %s results:\n%s", format, out.String())
			}
		})
	}
}
