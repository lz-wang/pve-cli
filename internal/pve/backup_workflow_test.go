package pve

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/ssh"
)

const workflowArchive = "local:backup/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst"

func workflowHarness(t *testing.T) (*BackupCopyRestoreWorkflow, *fakeBackend, *fakeBackend, *scriptedRunner, *scriptedRunner) {
	t.Helper()
	withPartToken(t)
	source := &fakeBackend{
		nodes: []output.NodeRow{{Name: "n150", Status: "online"}},
		lxcs: map[string]map[int]*fakeGuest{"n150": {101: {
			row: output.GuestRow{Kind: "lxc", VMID: 101, Node: "n150", Name: "app", Status: "stopped"},
		}}},
		backupRows: map[string]map[string][]output.BackupRow{
			"n150": {"local": {{
				Node: "n150", Storage: "local", Kind: "lxc", VMID: 101, VolID: workflowArchive,
				Size: uint64(len(transferPayload)), Format: "tar.zst", CTime: uint64(time.Now().Unix()),
			}}},
		},
	}
	target := &fakeBackend{
		nodes: []output.NodeRow{{Name: "pve8845", Status: "online"}},
		lxcs:  map[string]map[int]*fakeGuest{"pve8845": {}},
		storageRows: map[string][]output.StorageRow{
			"pve8845": {{Node: "pve8845", Storage: "backup-dst", Type: "dir", Active: true, Enabled: true, Content: "backup", Avail: 1 << 30}},
		},
		backupRows: map[string]map[string][]output.BackupRow{
			// PVE indexes transferred dir-storage archives automatically.
			"pve8845": {"backup-dst": {{
				Node: "pve8845", Storage: "backup-dst", Kind: "lxc", VMID: 101,
				VolID: "backup-dst:backup/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst",
				Size:  uint64(len(transferPayload)), Format: "tar.zst", CTime: 1710000000,
			}}},
		},
		networkRows: map[string][]output.NetworkRow{
			"pve8845": {{Node: "pve8845", Name: "vmbr0", Type: "bridge", Active: true}},
		},
	}

	sum := sha256.Sum256([]byte(transferPayload))
	checksum := hex.EncodeToString(sum[:])
	const workflowTargetVolid = "backup-dst:backup/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst"
	sourceSSH := newScriptedRunner().
		on("pvesm path "+workflowArchive, ssh.Result{ExitCode: 0, Stdout: "/var/lib/vz/dump/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst\n"}).
		on("cat /var/lib/vz/dump/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst", ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("pvesm path "+workflowTargetVolid, ssh.Result{ExitCode: 0, Stdout: "/mnt/backups/dump/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst\n"}).
		on("test -e /mnt/backups/dump/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst", ssh.Result{ExitCode: 1}).
		on("find /mnt/backups/dump -maxdepth 1 -type f -name vzdump-lxc-101-2026_06_06-00_00_00.tar.zst.pve-cli-part-* -size "+fmt.Sprint(len(transferPayload))+"c", ssh.Result{ExitCode: 0}).
		on("sha256sum /mnt/backups/dump/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst.pve-cli-part-"+testPartToken, ssh.Result{ExitCode: 0, Stdout: checksum + "  f\n"}).
		on("pvesm list backup-dst --content backup", ssh.Result{ExitCode: 0, Stdout: workflowTargetVolid + " tar.zst backup 123\n"})

	sourceWithDirs := &transferTestAPI{fakeBackend: source, verify: map[string]error{"local": nil}}
	targetWithDirs := &transferTestAPI{fakeBackend: target, verify: map[string]error{"backup-dst": nil}}

	transfer := NewBackupTransferService(sourceWithDirs, "n150", sourceSSH, targetWithDirs, targetSSH, nil)
	backupRunner := TaskRunner{Wait: true, WaitTimeout: time.Second}
	backupSvc := NewBackupService(source, backupRunner)
	// PVE vzdump is an async task: the mock mirrors the real SDK contract of
	// a non-nil task handle on a successful submission.
	source.lxcs["n150"][101].task = &fakeTask{upid: "UPID:n150:vzdump:101:"}
	source.backupTask = &fakeTask{upid: "UPID:n150:vzdump:101:"}

	target.restoreTask = &fakeTask{upid: "UPID:pve8845:restore"}
	restoreBackend := &restoreWorkflowBackend{fakeBackend: target}
	restoreSvc := NewRestoreService(restoreBackend, TaskRunner{Wait: true, WaitTimeout: time.Second})
	sourceGuests := NewLXCService(source, TaskRunner{}, nil, false)

	workflow := NewBackupCopyRestoreWorkflow(backupSvc, transfer, restoreSvc, sourceGuests, target)
	return workflow, source, target, sourceSSH, targetSSH
}

type restoreWorkflowBackend struct {
	*fakeBackend
}

// Restore simulates PVE: after the restore task, the target guest exists.
func (b *restoreWorkflowBackend) Restore(ctx context.Context, options RestoreOptions) (Task, error) {
	task, err := b.fakeBackend.Restore(ctx, options)
	if err == nil {
		if options.Kind == "vm" {
			b.vms[options.Node][options.VMID] = &fakeGuest{row: output.GuestRow{Kind: "vm", VMID: uint64(options.VMID), Node: options.Node, Status: "stopped"}}
			return task, err
		}
		if b.lxcs[options.Node] == nil {
			b.lxcs[options.Node] = map[int]*fakeGuest{}
		}
		if b.lxcs[options.Node][options.VMID] == nil {
			b.lxcs[options.Node][options.VMID] = &fakeGuest{row: output.GuestRow{
				Kind: "lxc", VMID: uint64(options.VMID), Node: options.Node, Status: "stopped",
			}}
		}
	}
	return task, err
}

func workflowOptions() BackupCopyRestoreOptions {
	return BackupCopyRestoreOptions{
		VMID:          101,
		BackupStorage: "local",
		TargetStorage: "backup-dst",
		TargetNode:    "pve8845",
		TargetVMID:    201,
	}
}

// The full pipeline records every stage independently. The post-check
// always carries unconfirmed risks (MAC/IP and DHCP are not observable via
// the API), so the overall result is warning — never an unconditional
// "safe to use" succeeded for an unattended agent.
func TestBackupCopyRestoreWorkflowAllStages(t *testing.T) {
	workflow, source, target, _, _ := workflowHarness(t)

	result, err := workflow.Run(context.Background(), workflowOptions())
	if err != nil {
		t.Fatalf("workflow: %v", err)
	}
	stages := map[string]output.WorkflowStageResult{}
	for _, stage := range result.Stages {
		stages[stage.Stage] = stage
	}
	for _, name := range []string{"backup", "transfer", "restore"} {
		if _, ok := stages[name]; !ok {
			t.Fatalf("missing stage %q: %+v", name, result.Stages)
		}
		if stages[name].Status != "succeeded" {
			t.Fatalf("stage %s = %+v", name, stages[name])
		}
	}
	if stages["post-check"].Status != "warning" {
		t.Fatalf("post-check = %+v, want warning (unconfirmed MAC/IP risks)", stages["post-check"])
	}
	if result.Status != "warning" {
		t.Fatalf("status = %q, want warning — the target must not be reported unconditionally safe", result.Status)
	}
	if result.Archive != workflowArchive {
		t.Fatalf("archive = %q", result.Archive)
	}
	_ = source
	_ = target
}

// An explicit archive skips the backup stage.
func TestBackupCopyRestoreWorkflowSkipsBackupWithArchive(t *testing.T) {
	workflow, _, _, _, _ := workflowHarness(t)
	options := workflowOptions()
	options.Archive = workflowArchive

	result, err := workflow.Run(context.Background(), options)
	if err != nil {
		t.Fatalf("workflow: %v", err)
	}
	stages := map[string]output.WorkflowStageResult{}
	for _, stage := range result.Stages {
		stages[stage.Stage] = stage
	}
	if stages["backup"].Status != "skipped" {
		t.Fatalf("backup stage = %+v, want skipped", stages["backup"])
	}
	if stages["transfer"].Status != "succeeded" {
		t.Fatalf("transfer = %+v", stages["transfer"])
	}
}

// Documented continuation (test matrix): the process died after the backup
// transfer completed but before the restore started. Re-running with
// --archive verifies the already-published file by checksum and continues
// to the restore stage instead of refusing on the existing file.
func TestBackupCopyRestoreWorkflowContinuesFromArchiveAfterTransfer(t *testing.T) {
	workflow, _, _, sourceSSH, targetSSH := workflowHarness(t)
	checksum := dataSHA(transferPayload)
	targetSSH.on("test -e /mnt/backups/backup/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst", ssh.Result{ExitCode: 0})
	targetSSH.on("sha256sum /mnt/backups/backup/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst", ssh.Result{ExitCode: 0, Stdout: checksum + "  f\n"})
	sourceSSH.on("sha256sum /var/lib/vz/backup/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst", ssh.Result{ExitCode: 0, Stdout: checksum + "  f\n"})

	options := workflowOptions()
	options.Archive = workflowArchive

	result, err := workflow.Run(context.Background(), options)
	if err != nil {
		t.Fatalf("workflow continuation: %v", err)
	}
	stages := map[string]output.WorkflowStageResult{}
	for _, stage := range result.Stages {
		stages[stage.Stage] = stage
	}
	if stages["backup"].Status != "skipped" {
		t.Fatalf("backup stage = %+v, want skipped", stages["backup"])
	}
	if stages["transfer"].Status != "succeeded" {
		t.Fatalf("transfer = %+v, want an idempotent verified continuation", stages["transfer"])
	}
	if stages["restore"].Status != "succeeded" {
		t.Fatalf("restore = %+v, want the continuation to reach the restore stage", stages["restore"])
	}
	if result.Status == "failed" {
		t.Fatalf("status = %q", result.Status)
	}
}

// P0-3/P1-2: an existing target guest is never treated as a restored
// resource — the same VMID does not prove it originated from this workflow.
// VMIDs are cluster-global: the check covers every node, so an unrelated
// guest on a node other than the target node is still refused before any
// backup or transfer is wasted.
func TestBackupCopyRestoreWorkflowRejectsExistingTarget(t *testing.T) {
	workflow, source, target, sourceSSH, targetSSH := workflowHarness(t)
	// The target guest may be completely unrelated to this workflow — and
	// it lives on a DIFFERENT node than the requested target node.
	target.nodes = append(target.nodes, output.NodeRow{Name: "pve2", Status: "online"})
	target.lxcRows = map[string][]output.GuestRow{
		"pve2": {{Kind: "lxc", VMID: 201, Node: "pve2", Status: "stopped"}},
	}

	result, err := workflow.Run(context.Background(), workflowOptions())
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict", err)
	}
	if result.Status != "failed" {
		t.Fatalf("status = %q, want failed", result.Status)
	}
	for _, stage := range result.Stages {
		if stage.Status == "succeeded" {
			t.Fatalf("stage %s succeeded on a refused workflow: %+v", stage.Stage, stage)
		}
	}
	if source.backupCalls != 0 {
		t.Fatalf("backup ran %d times on a refused workflow", source.backupCalls)
	}
	if sourceSSH.saw("cat") || targetSSH.saw("test -e") {
		t.Fatal("transfer ran on a refused workflow")
	}
}

// P1-1/P1-2 ruling applied to the workflow: an unreadable target inventory
// must fail the run closed — it never reads as "target absent, proceed".
// The global VMID check lists every node's guests, so a listing failure is
// an unverifiable target.
type workflowInventoryBackend struct {
	*fakeBackend
	nodesErr error
	lxcErr   error
}

func (b *workflowInventoryBackend) Nodes(context.Context) ([]output.NodeRow, error) {
	if b.nodesErr != nil {
		return nil, b.nodesErr
	}
	return b.fakeBackend.Nodes(context.Background())
}

func (b *workflowInventoryBackend) LXCs(ctx context.Context, node string) ([]output.GuestRow, error) {
	if b.lxcErr != nil {
		return nil, b.lxcErr
	}
	return b.fakeBackend.LXCs(ctx, node)
}

func TestBackupCopyRestoreWorkflowFailsClosedOnTargetInventoryError(t *testing.T) {
	cases := []struct {
		name     string
		nodesErr error
		lxcErr   error
	}{
		{"node enumeration fails", errors.New("connection refused"), nil},
		{"guest listing fails", nil, errors.New("connection refused")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workflow, source, target, sourceSSH, _ := workflowHarness(t)
			wrapped := &workflowInventoryBackend{fakeBackend: target, nodesErr: tc.nodesErr, lxcErr: tc.lxcErr}
			// The restore service (the global VMID check) must run against
			// the same broken inventory the workflow sees.
			restores := NewRestoreService(wrapped, TaskRunner{Wait: true, WaitTimeout: time.Second})
			closer := NewBackupCopyRestoreWorkflow(workflow.backups, workflow.transfers, restores, workflow.guests, wrapped)

			result, err := closer.Run(context.Background(), workflowOptions())
			if err == nil {
				t.Fatalf("workflow proceeded on a broken inventory (status %q)", result.Status)
			}
			if result.Status != "failed" {
				t.Fatalf("status = %q, want failed", result.Status)
			}
			if source.backupCalls != 0 {
				t.Fatalf("backup ran on an unverifiable target: %d calls", source.backupCalls)
			}
			if sourceSSH.saw("cat") {
				t.Fatal("transfer ran on an unverifiable target")
			}
		})
	}
}

// P1-7: the workflow must only continue from an archive created by THIS
// run — picking the newest listed archive proves nothing about its origin.
func TestBackupCopyRestoreWorkflowRejectsStaleArchive(t *testing.T) {
	workflow, _, _, sourceSSH, targetSSH := workflowHarness(t)
	// The listing only offers an archive created long before this run.
	reader := workflow.backups.backend.(*fakeBackend)
	reader.backupRows["n150"]["local"] = []output.BackupRow{{
		Node: "n150", Storage: "local", Kind: "lxc", VMID: 101, VolID: workflowArchive,
		Size: uint64(len(transferPayload)), Format: "tar.zst", CTime: 1710000000,
	}}

	result, err := workflow.Run(context.Background(), workflowOptions())
	if err == nil {
		t.Fatal("stale archive must not silently pass as this run's backup")
	}
	if result.Status != "failed" {
		t.Fatalf("status = %q, want failed", result.Status)
	}
	stages := map[string]output.WorkflowStageResult{}
	for _, stage := range result.Stages {
		stages[stage.Stage] = stage
	}
	if stages["backup"].Status != "failed" {
		t.Fatalf("backup stage = %+v, want failed", stages["backup"])
	}
	if !strings.Contains(stages["backup"].Detail, "--archive") {
		t.Fatalf("backup detail = %q, want an exact --archive continuation hint", stages["backup"].Detail)
	}
	if sourceSSH.saw("cat") || targetSSH.saw("test -e") {
		t.Fatal("transfer ran from an uncorrelated archive")
	}
}

// P1-3: a succeeded restore task with a failed post-restore configuration
// must not be reported as a fully succeeded restore stage. The stage reads
// partial, the workflow fails, and the repair responsibility is named.
func TestBackupCopyRestoreWorkflowReportsPartialRestore(t *testing.T) {
	workflow, _, _, _, targetSSH := workflowHarness(t)
	options := workflowOptions()
	// The bridge mapping applies after the restore task; the workflow's
	// restore backend lacks native config access, so the mapping fails
	// while the restore task itself completed.
	options.BridgeMap = map[string]string{"vmbr0": "vmbr0"}

	result, err := workflow.Run(context.Background(), options)
	if err == nil {
		t.Fatal("post-restore configuration failure must fail the workflow")
	}
	// P1-3: the archive restored and the target guest exists — the workflow
	// is partial (succeeded restore, failed post-configuration), never a
	// bare failed that hides the restored guest.
	if result.Status != "partial" {
		t.Fatalf("status = %q, want partial (restore succeeded, configuration failed)", result.Status)
	}
	var restore output.WorkflowStageResult
	found := false
	for _, stage := range result.Stages {
		if stage.Stage == "restore" {
			restore = stage
			found = true
		}
	}
	if !found {
		t.Fatalf("restore stage missing: %+v", result.Stages)
	}
	if restore.Status != "partial" {
		t.Fatalf("restore stage = %+v, want partial (task succeeded, configuration failed)", restore)
	}
	if restore.Task == "" {
		t.Fatalf("restore stage must keep the succeeded task UPID: %+v", restore)
	}
	if !strings.Contains(restore.Detail, "bridge") {
		t.Fatalf("restore detail = %q, want the failing configuration step", restore.Detail)
	}
	if targetSSH.saw("umount") {
		t.Fatal("unexpected host interaction")
	}
}

// The preflight refusal covers qemu VMs too: a VMID occupied by a VM is
// still an existing unrelated guest, and refusing late (after backup and
// transfer) would waste the whole pipeline.
func TestBackupCopyRestoreWorkflowRejectsExistingVMTarget(t *testing.T) {
	workflow, source, target, sourceSSH, targetSSH := workflowHarness(t)
	target.vmRows = map[string][]output.GuestRow{
		"pve8845": {{Kind: "vm", VMID: 201, Node: "pve8845", Status: "stopped"}},
	}

	result, err := workflow.Run(context.Background(), workflowOptions())
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v, want ErrConflict for a VM-occupied target VMID", err)
	}
	if result.Status != "failed" {
		t.Fatalf("status = %q, want failed", result.Status)
	}
	if source.backupCalls != 0 {
		t.Fatalf("backup ran on a refused workflow: %d calls", source.backupCalls)
	}
	if sourceSSH.saw("cat") || targetSSH.saw("test -e") {
		t.Fatal("transfer ran on a refused workflow")
	}
}

// P2: the workflow identifies its archive from the vzdump task log, not the
// time window: a backup of the same guest that started concurrently (higher
// ctime, still inside the window) can never be misattributed to this run.
func TestBackupCopyRestoreWorkflowPicksArchiveFromTaskLog(t *testing.T) {
	workflow, source, _, sourceSSH, targetSSH := workflowHarness(t)
	reader := workflow.backups.backend.(*fakeBackend)
	thisRun := "local:backup/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst"
	concurrent := "local:backup/vzdump-lxc-101-2026_06_06-00_05_00.tar.zst"
	now := uint64(time.Now().Unix())
	reader.backupRows["n150"]["local"] = []output.BackupRow{
		{Node: "n150", Storage: "local", Kind: "lxc", VMID: 101, VolID: thisRun, Size: uint64(len(transferPayload)), Format: "tar.zst", CTime: now},
		// A concurrently started backup finished later — the naive time
		// window would pick this one.
		{Node: "n150", Storage: "local", Kind: "lxc", VMID: 101, VolID: concurrent, Size: 999, Format: "tar.zst", CTime: now + 60},
	}
	// The vzdump task log names the archive THIS run created.
	const backupUPID = "UPID:n150:0000ABCD:00001234:6839F4A1:vzdump:101:root@pam:"
	reader.backupTask = &fakeTask{upid: backupUPID}
	source.lxcs["n150"][101].task = &fakeTask{upid: backupUPID}
	reader.taskLogPages = map[string][][]output.TaskLogRow{
		backupUPID: {{
			{Text: "INFO: Creating vzdump archive '/var/lib/vz/dump/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst'"},
		}},
	}

	result, err := workflow.Run(context.Background(), workflowOptions())
	if err != nil {
		t.Fatalf("workflow: %v", err)
	}
	if result.Archive != thisRun {
		t.Fatalf("archive = %q, want the task-log-named archive, not the concurrent one", result.Archive)
	}
	if !sourceSSH.saw("cat /var/lib/vz/dump/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst") {
		t.Fatalf("source commands = %v", sourceSSH.calls)
	}
	_ = targetSSH
}

// A failing stage stops the workflow; earlier stages keep their results and
// nothing rolls back automatically.
func TestBackupCopyRestoreWorkflowStopsOnFailure(t *testing.T) {
	workflow, _, target, _, targetSSH := workflowHarness(t)
	// The transfer fails: the target file already exists (conflict).
	targetSSH.on("test -e /mnt/backups/dump/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst", ssh.Result{ExitCode: 0})
	_ = target

	result, err := workflow.Run(context.Background(), workflowOptions())
	if err == nil {
		t.Fatal("expected workflow failure")
	}
	if result.Status != "failed" {
		t.Fatalf("status = %q", result.Status)
	}
	stages := map[string]output.WorkflowStageResult{}
	for _, stage := range result.Stages {
		stages[stage.Stage] = stage
	}
	if stages["backup"].Status != "succeeded" {
		t.Fatalf("backup = %+v", stages["backup"])
	}
	if stages["transfer"].Status != "failed" {
		t.Fatalf("transfer = %+v", stages["transfer"])
	}
	if _, exists := stages["restore"]; exists {
		t.Fatalf("restore must not run after a failed transfer: %+v", stages["restore"])
	}
	found := false
	for _, stage := range result.Stages {
		if stage.Stage == "post-check" {
			found = true
		}
	}
	if found {
		t.Fatal("post-check must not run after a failure")
	}
}

func TestBackupCopyRestoreWorkflowValidations(t *testing.T) {
	workflow, _, _, _, _ := workflowHarness(t)
	if _, err := workflow.Run(context.Background(), BackupCopyRestoreOptions{VMID: 0}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v", err)
	}
	if _, err := workflow.Run(context.Background(), BackupCopyRestoreOptions{VMID: 101}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want missing backup storage or archive", err)
	}
	if _, err := workflow.Run(context.Background(), BackupCopyRestoreOptions{VMID: 101, BackupStorage: "local"}); !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), "target-storage") {
		t.Fatalf("err = %v", err)
	}
}

// P1-3: a backup task whose outcome cannot be confirmed (wait timeout)
// keeps the whole workflow unknown: rerunning the pipeline blindly could
// submit a second backup for an operation that may still be running.
func TestBackupCopyRestoreWorkflowKeepsUnknownOnBackupTimeout(t *testing.T) {
	workflow, source, _, sourceSSH, _ := workflowHarness(t)
	source.backupTask = &fakeTask{upid: "UPID:n150:vzdump:101:", waitErr: errors.New("wait deadline exceeded")}

	result, err := workflow.Run(context.Background(), workflowOptions())
	if err == nil {
		t.Fatal("an unconfirmed backup wait must fail the workflow run")
	}
	if result.Status != "unknown" {
		t.Fatalf("status = %q, want unknown (backup outcome unconfirmed)", result.Status)
	}
	// P1-4: an unconfirmed workflow outcome exits 5, not the generic 1.
	if !errors.Is(err, ErrUncertain) {
		t.Fatalf("err = %v, want ErrUncertain (exit code 5 contract)", err)
	}
	var backup output.WorkflowStageResult
	for _, stage := range result.Stages {
		if stage.Stage == "backup" {
			backup = stage
		}
	}
	if backup.Status != "unknown" || backup.Task != "UPID:n150:vzdump:101:" {
		t.Fatalf("backup stage = %+v, want unknown with the submitted UPID", backup)
	}
	if sourceSSH.saw("cat") {
		t.Fatal("the pipeline must not transfer on an unconfirmed backup")
	}
}

// P1-3: a restore task whose outcome cannot be confirmed keeps the whole
// workflow unknown: the archive may or may not have restored, and the
// target VMID may be occupied by an operation still in flight.
func TestBackupCopyRestoreWorkflowKeepsUnknownOnRestoreTimeout(t *testing.T) {
	workflow, _, _, _, _ := workflowHarness(t)
	backend := workflow.restores.backend.(*restoreWorkflowBackend)
	backend.restoreTask = &fakeTask{upid: "UPID:pve8845:restore", waitErr: errors.New("wait deadline exceeded")}

	result, err := workflow.Run(context.Background(), workflowOptions())
	if err == nil {
		t.Fatal("an unconfirmed restore wait must fail the workflow run")
	}
	if result.Status != "unknown" {
		t.Fatalf("status = %q, want unknown (restore outcome unconfirmed)", result.Status)
	}
	// P1-4: an unconfirmed workflow outcome exits 5, not the generic 1.
	if !errors.Is(err, ErrUncertain) {
		t.Fatalf("err = %v, want ErrUncertain (exit code 5 contract)", err)
	}
	var restore output.WorkflowStageResult
	for _, stage := range result.Stages {
		if stage.Stage == "restore" {
			restore = stage
		}
	}
	if restore.Status != "unknown" || restore.Task != "UPID:pve8845:restore" {
		t.Fatalf("restore stage = %+v, want unknown with the submitted UPID", restore)
	}
}

// P1-2: a backup submission that fails without proving PVE rejected it
// (HTTP 5xx, timeout) keeps the whole workflow unknown, never a bare failed:
// the backup may still have started, and rerunning blindly could submit a
// second one.
func TestBackupCopyRestoreWorkflowKeepsUnknownOnBackupSubmitFailure(t *testing.T) {
	workflow, source, _, sourceSSH, _ := workflowHarness(t)
	source.backupSubmitErr = &APIError{HTTPStatus: 500, Category: CategoryUnavailable, Message: "internal error", kind: ErrUnavailable}

	result, err := workflow.Run(context.Background(), workflowOptions())
	if err == nil {
		t.Fatal("an unconfirmed backup submission must fail the workflow run")
	}
	if result.Status != "unknown" {
		t.Fatalf("status = %q, want unknown (backup outcome unproven)", result.Status)
	}
	// P1-4: an unconfirmed workflow outcome exits 5, not the generic 1.
	if !errors.Is(err, ErrUncertain) {
		t.Fatalf("err = %v, want ErrUncertain (exit code 5 contract)", err)
	}
	var backup output.WorkflowStageResult
	for _, stage := range result.Stages {
		if stage.Stage == "backup" {
			backup = stage
		}
	}
	if backup.Status != "unknown" {
		t.Fatalf("backup stage = %+v, want unknown", backup)
	}
	if sourceSSH.saw("cat") {
		t.Fatal("the pipeline must not transfer on an unconfirmed backup")
	}
}

// P1-2: a restore submission failure without a provable rejection keeps the
// workflow unknown: the target VMID may be occupied by a restore still in
// flight.
func TestBackupCopyRestoreWorkflowKeepsUnknownOnRestoreSubmitFailure(t *testing.T) {
	workflow, _, target, _, _ := workflowHarness(t)
	target.restoreSubmitErr = &APIError{HTTPStatus: 500, Category: CategoryUnavailable, Message: "internal error", kind: ErrUnavailable}

	result, err := workflow.Run(context.Background(), workflowOptions())
	if err == nil {
		t.Fatal("an unconfirmed restore submission must fail the workflow run")
	}
	if result.Status != "unknown" {
		t.Fatalf("status = %q, want unknown (restore outcome unproven)", result.Status)
	}
	// P1-4: an unconfirmed workflow outcome exits 5, not the generic 1.
	if !errors.Is(err, ErrUncertain) {
		t.Fatalf("err = %v, want ErrUncertain (exit code 5 contract)", err)
	}
	var restore output.WorkflowStageResult
	for _, stage := range result.Stages {
		if stage.Stage == "restore" {
			restore = stage
		}
	}
	if restore.Status != "unknown" {
		t.Fatalf("restore stage = %+v, want unknown", restore)
	}
}

// P1-3: the task log names archive A but the storage inventory lists only a
// different archive B from the same time window: the workflow must fail and
// never fall back to B — transferring a file the log does not corroborate
// could publish an archive this run did not create.
func TestBackupCopyRestoreWorkflowRefusesToGuessWhenLoggedArchiveMissing(t *testing.T) {
	workflow, source, _, sourceSSH, targetSSH := workflowHarness(t)
	reader := workflow.backups.backend.(*fakeBackend)
	const logged = "vzdump-lxc-101-2026_06_06-00_00_00.tar.zst"
	other := "local:backup/vzdump-lxc-101-2026_06_06-00_05_00.tar.zst"
	now := uint64(time.Now().Unix())
	// The inventory lists only the OTHER archive from the same time window.
	reader.backupRows["n150"]["local"] = []output.BackupRow{
		{Node: "n150", Storage: "local", Kind: "lxc", VMID: 101, VolID: other, Size: 999, Format: "tar.zst", CTime: now + 60},
	}
	const backupUPID = "UPID:n150:0000ABCD:00001234:6839F4A1:vzdump:101:root@pam:"
	reader.backupTask = &fakeTask{upid: backupUPID}
	source.lxcs["n150"][101].task = &fakeTask{upid: backupUPID}
	reader.taskLogPages = map[string][][]output.TaskLogRow{
		backupUPID: {{
			{Text: "INFO: Creating vzdump archive '/var/lib/vz/dump/" + logged + "'"},
		}},
	}

	result, err := workflow.Run(context.Background(), workflowOptions())
	if err == nil {
		t.Fatal("a logged archive missing from the inventory must fail the workflow")
	}
	if result.Status != "failed" {
		t.Fatalf("status = %q, want failed (the log names an archive the inventory does not list)", result.Status)
	}
	var backup output.WorkflowStageResult
	for _, stage := range result.Stages {
		if stage.Stage == "backup" {
			backup = stage
		}
	}
	if backup.Status != "failed" || !strings.Contains(backup.Detail, logged) {
		t.Fatalf("backup stage = %+v, want failed while naming the logged archive %s", backup, logged)
	}
	if strings.Contains(backup.Detail, "00_05_00") {
		t.Fatalf("backup detail must not offer the mismatched archive: %q", backup.Detail)
	}
	if sourceSSH.saw("cat") || targetSSH.saw("test -e") {
		t.Fatal("transfer ran on an archive the task log does not corroborate")
	}
}

// P1-3: a transfer that published the archive but could not verify the
// target inventory keeps the published fact: the workflow reports partial,
// never a bare failed that hides the existing archive.
func TestBackupCopyRestoreWorkflowKeepsPartialOnTransferInventoryFailure(t *testing.T) {
	workflow, _, _, _, targetSSH := workflowHarness(t)
	targetSSH.on("pvesm list backup-dst --content backup", ssh.Result{ExitCode: 1, Stderr: "storage busy\n"})

	result, err := workflow.Run(context.Background(), workflowOptions())
	if err == nil {
		t.Fatal("an unverified inventory must fail the workflow run")
	}
	if result.Status != "partial" {
		t.Fatalf("status = %q, want partial (archive published, verification unfinished)", result.Status)
	}
	var transfer output.WorkflowStageResult
	for _, stage := range result.Stages {
		if stage.Stage == "transfer" {
			transfer = stage
		}
	}
	if transfer.Status != "partial" {
		t.Fatalf("transfer stage = %+v, want partial", transfer)
	}
}

// P1-3 (review): a post-check that ran and failed against a fully restored
// guest reports partial: every mutating stage succeeded and the target
// guest exists — a bare failed would invite an agent to discard the
// restored guest or rerun the whole pipeline into a VMID conflict.
func TestBackupCopyRestoreWorkflowReportsPartialWhenPostCheckFails(t *testing.T) {
	workflow, _, target, _, _ := workflowHarness(t)
	// The post-check sees a target cluster that turned unreachable right
	// after the restore completed; the restore backend itself stays healthy.
	broken := &workflowInventoryBackend{fakeBackend: target, nodesErr: errors.New("connection refused")}
	closer := NewBackupCopyRestoreWorkflow(workflow.backups, workflow.transfers, workflow.restores, workflow.guests, broken)

	result, err := closer.Run(context.Background(), workflowOptions())
	if err == nil {
		t.Fatal("a failing post-check must fail the workflow run")
	}
	if result.Status != "partial" {
		t.Fatalf("status = %q, want partial (restore succeeded, check failed)", result.Status)
	}
	var postCheck output.WorkflowStageResult
	found := false
	for _, stage := range result.Stages {
		if stage.Stage == "post-check" {
			postCheck = stage
			found = true
		}
	}
	if !found {
		t.Fatalf("post-check stage missing: %+v", result.Stages)
	}
	if postCheck.Status != "failed" {
		t.Fatalf("post-check stage = %+v, want failed (the check itself failed)", postCheck)
	}
	if !strings.Contains(postCheck.Detail, "target") {
		t.Fatalf("post-check detail = %q, want the failing check", postCheck.Detail)
	}
}

func TestBackupCopyRestoreWorkflowSeparatesRestoreStorage(t *testing.T) {
	for _, storage := range []string{"", "local-lvm"} {
		t.Run("storage="+storage, func(t *testing.T) {
			workflow, _, target, _, _ := workflowHarness(t)
			target.storageRows["pve8845"] = append(target.storageRows["pve8845"], output.StorageRow{
				Node: "pve8845", Storage: "local-lvm", Type: "lvmthin", Active: true, Enabled: true, Content: "rootdir", Avail: 10 << 30,
			})
			options := workflowOptions()
			options.RestoreStorage = storage
			result, err := workflow.Run(context.Background(), options)
			if err != nil {
				t.Fatalf("workflow: %v (%+v)", err, result)
			}
			if target.restoreOptions.Storage != storage || target.restoreOptions.Archive != "backup-dst:backup/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst" {
				t.Fatalf("restore options = %+v", target.restoreOptions)
			}
		})
	}
}

func TestWorkflowRejectRunningVM(t *testing.T) {
	w, src, _, _, _ := workflowHarness(t)
	src.vms = map[string]map[int]*fakeGuest{"n150": {101: {row: output.GuestRow{Kind: "vm", Node: "n150", VMID: 101, Status: "running"}}}}
	w.guests = NewVMService(src, TaskRunner{}, nil, false)
	o := workflowOptions()
	o.Kind = "vm"
	o.RestoreStorage = "images"
	r, e := w.Run(context.Background(), o)
	if !errors.Is(e, ErrConflict) || r.Resource != "vm" || r.Status != "failed" {
		t.Fatalf("%+v %v", r, e)
	}
}

type vmArchiveSource struct{ *transferTestAPI }

func (vmArchiveSource) ArchiveConfig(context.Context, string, string) (map[string]any, error) {
	return map[string]any{"scsi0": "images:x,size=1G"}, nil
}

func TestOfflineVMWorkflow(t *testing.T) {
	for _, tc := range []string{"success", "shared capacity", "missing log", "wrong node"} {
		t.Run(tc, func(t *testing.T) {
			w, s, d, a, b := workflowHarness(t)
			repl := strings.NewReplacer("vzdump-lxc", "vzdump-qemu", "tar.zst", "vma.zst")
			for _, runner := range []*scriptedRunner{a, b} {
				script := map[string]ssh.Result{}
				for k, v := range runner.script {
					v.Stdout = repl.Replace(v.Stdout)
					script[repl.Replace(k)] = v
				}
				runner.script = script
			}
			for _, r := range []*output.BackupRow{&s.backupRows["n150"]["local"][0], &d.backupRows["pve8845"]["backup-dst"][0]} {
				r.VolID = repl.Replace(r.VolID)
				r.Kind = "vm"
				r.Format = "vma.zst"
			}
			if tc == "wrong node" {
				s.backupRows["n150"]["local"][0].Node = "other"
			}
			s.vms = s.lxcs
			s.lxcs = nil
			g := s.vms["n150"][101]
			g.row.Kind = "vm"
			const id = "UPID:n150:0000ABCD:00001234:6839F4A1:vzdump:101:root@pam:"
			g.task = &fakeTask{upid: id}
			s.backupTask = g.task
			if tc != "missing log" {
				s.taskLogPages = map[string][][]output.TaskLogRow{id: {{{Text: "INFO: Creating vzdump archive '/var/lib/vz/dump/vzdump-qemu-101-2026_06_06-00_00_00.vma.zst'"}}}}
			}
			d.vms = map[string]map[int]*fakeGuest{"pve8845": {}}
			st := &d.storageRows["pve8845"][0]
			st.Content = "backup,images"
			if tc != "shared capacity" {
				st.Avail *= 2
			}
			w.transfers.sourceAPI = vmArchiveSource{w.transfers.sourceAPI.(*transferTestAPI)}
			w.guests = NewVMService(s, TaskRunner{}, nil, false)
			w.target = &restoreTestBackend{d, map[string]any{"onboot": 0}}
			o := workflowOptions()
			o.Kind = "vm"
			o.RestoreStorage = o.TargetStorage
			r, e := w.Run(context.Background(), o)
			if tc == "success" {
				if r.Receipt == nil || r.Receipt.Origin != "task_log" || r.Receipt.BackupUPID != id || r.Receipt.RestoreUPID == "" || len(r.Receipt.SHA256) != 64 {
					t.Fatalf("receipt: %+v", r.Receipt)
				}
				if e != nil || r.Status != "warning" || d.restoreOptions.Kind != "vm" || len(r.Stages) != 4 {
					t.Fatalf("%+v %v", r, e)
				}
			} else if e == nil || len(b.calls) != 0 || r.Stages[0].Task != id {
				t.Fatalf("%+v %v", r, e)
			}
		})
	}
}
