package pve

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/lz-wang/pve-cli/v3/internal/output"
	"github.com/lz-wang/pve-cli/v3/internal/ssh"
)

// scriptedRunner replays canned results per "command args" key and records
// the call order. Sequences (onSeq) replay in order before falling back to
// the single canned result.
type scriptedRunner struct {
	mu       sync.Mutex
	calls    []string
	stdinOf  map[string]io.Reader
	script   map[string]ssh.Result
	sequence map[string][]ssh.Result
	defaults ssh.Result
}

func newScriptedRunner() *scriptedRunner {
	return &scriptedRunner{script: map[string]ssh.Result{}, sequence: map[string][]ssh.Result{}, defaults: ssh.Result{ExitCode: 0}}
}

func (r *scriptedRunner) on(command string, result ssh.Result) *scriptedRunner {
	r.script[command] = result
	return r
}

// onSeq queues ordered results for a command key.
func (r *scriptedRunner) onSeq(command string, results ...ssh.Result) *scriptedRunner {
	r.sequence[command] = append(r.sequence[command], results...)
	return r
}

func (r *scriptedRunner) Run(_ context.Context, stdin io.Reader, stdout, _ io.Writer, command string, args ...string) (ssh.Result, error) {
	r.mu.Lock()
	key := strings.Join(append([]string{command}, args...), " ")
	r.calls = append(r.calls, key)
	if stdin != nil {
		if r.stdinOf == nil {
			r.stdinOf = map[string]io.Reader{}
		}
		r.stdinOf[key] = stdin
	}
	result := r.defaults
	if queued := r.sequence[key]; len(queued) > 0 {
		result = queued[0]
		r.sequence[key] = queued[1:]
	} else if scripted, ok := r.script[key]; ok {
		result = scripted
	}
	r.mu.Unlock()

	// Behave like the real transport: stream stdout into the sink and
	// consume stdin to EOF (like dd) so pipelined transfers never break.
	if stdin != nil {
		done := make(chan struct{})
		go func() {
			_, _ = io.Copy(io.Discard, stdin)
			close(done)
		}()
		<-done
	}
	if stdout != nil && result.Stdout != "" {
		if _, err := stdout.Write([]byte(result.Stdout)); err != nil {
			return result, err
		}
	}
	return result, nil
}

func (r *scriptedRunner) saw(commandPart string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, call := range r.calls {
		if strings.Contains(call, commandPart) {
			return true
		}
	}
	return false
}

// transferTestAPI implements the backup storage contract check: a storage is
// a dir storage with backup content only when listed with a nil error.
type transferTestAPI struct {
	*fakeBackend
	verify map[string]error
}

func (a *transferTestAPI) VerifyBackupStorage(_ context.Context, storage string) error {
	if err, ok := a.verify[storage]; ok {
		return err
	}
	return fmt.Errorf("%w: storage %s is not a supported dir storage", ErrInvalid, storage)
}

const transferPayload = "vzdump-payload-bytes"

// The default PVE dir-storage layout: backup archives live in the physical
// dump/ directory, not in a "backup/" subdirectory of the storage root.
const (
	transferVolid = "local:backup/vzdump-lxc-101-2026_06_06-00_00_00.tar.zst"
	transferName  = "vzdump-lxc-101-2026_06_06-00_00_00.tar.zst"
	transferFile  = "/var/lib/vz/dump/" + transferName
	targetVolid   = "backup-dst:backup/" + transferName
	targetFile    = "/mnt/backups/dump/" + transferName
	testPartToken = "t0ken"
	targetPart    = targetFile + ".pve-cli-part-" + testPartToken
)

// withPartToken pins the unique transfer suffix so scripted commands stay
// deterministic; every test with part-path scripts needs it.
func withPartToken(t *testing.T) {
	t.Helper()
	previous := PartToken
	PartToken = func() string { return testPartToken }
	t.Cleanup(func() { PartToken = previous })
}

func newTransferAPIs() (*transferTestAPI, *transferTestAPI) {
	sourceAPI := &transferTestAPI{fakeBackend: &fakeBackend{
		nodes: []output.NodeRow{{Name: "n150", Status: "online"}},
		backupRows: map[string]map[string][]output.BackupRow{
			"n150": {"local": {{
				Node: "n150", Storage: "local", Kind: "lxc", VMID: 101,
				VolID: transferVolid, Size: uint64(len(transferPayload)),
			}}},
		},
	}, verify: map[string]error{"local": nil}}
	targetAPI := &transferTestAPI{fakeBackend: &fakeBackend{
		nodes: []output.NodeRow{{Name: "pve8845", Status: "online"}},
	}, verify: map[string]error{"backup-dst": nil}}
	return sourceAPI, targetAPI
}

// defaultTransferScripts resolves both volume paths through `pvesm path` —
// the physical dump/ directories of the default dir-storage layout — and
// lets the target inventory list the published archive.
func defaultTransferScripts(sourceSSH, targetSSH *scriptedRunner) {
	sourceSSH.on("pvesm path "+transferVolid, ssh.Result{ExitCode: 0, Stdout: transferFile + "\n"})
	targetSSH.on("pvesm path "+targetVolid, ssh.Result{ExitCode: 0, Stdout: targetFile + "\n"})
	targetSSH.on("pvesm list backup-dst --content backup", ssh.Result{ExitCode: 0, Stdout: "Volid                                                    Format Type Size Filename\n" + targetVolid + " tar.zst backup " + fmt.Sprint(len(transferPayload)) + " " + transferName + "\n"})
}

func newTransferService(t *testing.T, sourceSSH, targetSSH *scriptedRunner, progress io.Writer) (*BackupTransferService, *transferTestAPI) {
	t.Helper()
	withPartToken(t)
	sourceAPI, targetAPI := newTransferAPIs()
	defaultTransferScripts(sourceSSH, targetSSH)
	return NewBackupTransferService(sourceAPI, "n150", sourceSSH, targetAPI, targetSSH, progress), targetAPI
}

func dataSHA(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:])
}

// P0-1: the transfer resolves the real host paths through `pvesm path` —
// the default dir-storage layout keeps archives in dump/ — and never
// treats the logical "backup/" volume namespace as a filesystem directory.
func TestBackupCopyResolvesPhysicalDumpPaths(t *testing.T) {
	sourceSSH := newScriptedRunner().on("cat "+transferFile, ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("test -e "+targetFile, ssh.Result{ExitCode: 1}).
		on("stat -c %s "+targetPart, ssh.Result{ExitCode: 1}).
		on("sha256sum "+targetPart, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  file\n"})
	var progress bytes.Buffer
	svc, _ := newTransferService(t, sourceSSH, targetSSH, &progress)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if result.TargetPath != targetFile {
		t.Fatalf("target path = %q, want the pvesm-resolved dump path", result.TargetPath)
	}
	if !sourceSSH.saw("cat "+transferFile) || sourceSSH.saw("cat /var/lib/vz/backup/") {
		t.Fatalf("source commands = %v", sourceSSH.calls)
	}
	if !targetSSH.saw("dd of="+targetPart) || targetSSH.saw("dd of=/mnt/backups/backup/") {
		t.Fatalf("target commands = %v", targetSSH.calls)
	}
}

// content-dirs overrides redirect the physical archive directory; the
// transfer must follow whatever `pvesm path` reports.
func TestBackupCopyFollowsCustomContentDirs(t *testing.T) {
	withPartToken(t)
	customFile := "/mnt/vzdump-archive/" + transferName
	customPart := customFile + ".pve-cli-part-" + testPartToken
	sourceAPI, targetAPI := newTransferAPIs()
	sourceSSH := newScriptedRunner().
		on("pvesm path "+transferVolid, ssh.Result{ExitCode: 0, Stdout: customFile + "\n"}).
		on("cat "+customFile, ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("pvesm path "+targetVolid, ssh.Result{ExitCode: 0, Stdout: customFile + "\n"}).
		on("test -e "+customFile, ssh.Result{ExitCode: 1}).
		on("sha256sum "+customPart, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  file\n"}).
		on("pvesm list backup-dst --content backup", ssh.Result{ExitCode: 0, Stdout: targetVolid + " tar.zst backup 123\n"})
	svc := NewBackupTransferService(sourceAPI, "n150", sourceSSH, targetAPI, targetSSH, nil)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if result.TargetPath != customFile {
		t.Fatalf("target path = %q, want the content-dirs path", result.TargetPath)
	}
	if !targetSSH.saw("dd of=" + customPart) {
		t.Fatalf("target commands = %v", targetSSH.calls)
	}
}

// A completed copy is recognizable by the target PVE storage inventory:
// the published archive must be listed by `pvesm list --content backup`.
func TestBackupCopyVerifiesTargetInventoryRecognition(t *testing.T) {
	sourceSSH := newScriptedRunner().on("cat "+transferFile, ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("test -e "+targetFile, ssh.Result{ExitCode: 1}).
		on("stat -c %s "+targetPart, ssh.Result{ExitCode: 1}).
		on("sha256sum "+targetPart, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  file\n"})
	svc, _ := newTransferService(t, sourceSSH, targetSSH, nil)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if result.Status != "succeeded" {
		t.Fatalf("result = %+v", result)
	}
	if !targetSSH.saw("pvesm list backup-dst --content backup") {
		t.Fatal("inventory recognition check missing")
	}
}

// A file that exists on disk but is not listed by the storage inventory is
// not a completed copy — e.g. an unrecognized archive extension.
func TestBackupCopyFailsWhenInventoryMissesArchive(t *testing.T) {
	withPartToken(t)
	sourceAPI, targetAPI := newTransferAPIs()
	sourceSSH := newScriptedRunner().
		on("pvesm path "+transferVolid, ssh.Result{ExitCode: 0, Stdout: transferFile + "\n"}).
		on("cat "+transferFile, ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("pvesm path "+targetVolid, ssh.Result{ExitCode: 0, Stdout: targetFile + "\n"}).
		on("test -e "+targetFile, ssh.Result{ExitCode: 1}).
		on("sha256sum "+targetPart, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  file\n"}).
		on("ln "+targetPart+" "+targetFile, ssh.Result{ExitCode: 0}).
		on("pvesm list backup-dst --content backup", ssh.Result{ExitCode: 0, Stdout: "Volid\nbackup-dst:backup/some-other-archive.tar.zst tar.zst backup 1 x\n"})
	svc := NewBackupTransferService(sourceAPI, "n150", sourceSSH, targetAPI, targetSSH, nil)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if !errors.Is(err, ErrConflict) || !strings.Contains(err.Error(), "inventory") {
		t.Fatalf("err = %v, want an inventory-recognition conflict", err)
	}
	if result.Status == "succeeded" {
		t.Fatalf("result = %+v", result)
	}
}

// The storage contract check runs before any host command: a non-dir or
// backup-incapable storage fails the copy up front.
func TestTransferContractRefusesUnsupportedStorage(t *testing.T) {
	sourceAPI, targetAPI := newTransferAPIs()
	targetAPI.verify = map[string]error{"backup-dst": fmt.Errorf("%w: storage backup-dst has type \"pbs\"", ErrInvalid)}
	sourceSSH, targetSSH := newScriptedRunner(), newScriptedRunner()
	defaultTransferScripts(sourceSSH, targetSSH)
	svc := NewBackupTransferService(sourceAPI, "n150", sourceSSH, targetAPI, targetSSH, nil)

	_, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want a storage-contract rejection", err)
	}
	if sourceSSH.saw("cat") || targetSSH.saw("dd") {
		t.Fatal("no host command may run against an unsupported storage")
	}
}

// A source storage that fails the contract check is refused before any
// host command as well.
func TestTransferContractRefusesUnsupportedSourceStorage(t *testing.T) {
	sourceAPI, targetAPI := newTransferAPIs()
	sourceAPI.verify = map[string]error{"local": fmt.Errorf("%w: storage local does not accept backup content", ErrInvalid)}
	sourceSSH, targetSSH := newScriptedRunner(), newScriptedRunner()
	defaultTransferScripts(sourceSSH, targetSSH)
	svc := NewBackupTransferService(sourceAPI, "n150", sourceSSH, targetAPI, targetSSH, nil)

	_, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want a source contract rejection", err)
	}
	if sourceSSH.saw("cat") {
		t.Fatal("no host command may run against an unsupported source storage")
	}
}

func TestBackupCopyTransfersVerifiesAndRenames(t *testing.T) {
	sourceSSH := newScriptedRunner().on("cat "+transferFile, ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("test -e "+targetFile, ssh.Result{ExitCode: 1}).
		on("stat -c %s "+targetPart, ssh.Result{ExitCode: 1}).
		on("sha256sum "+targetPart, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  file\n"})
	var progress bytes.Buffer
	svc, _ := newTransferService(t, sourceSSH, targetSSH, &progress)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if result.Status != "succeeded" || result.Bytes != uint64(len(transferPayload)) || result.SHA256 != dataSHA(transferPayload) {
		t.Fatalf("result = %+v", result)
	}
	if result.Resumed {
		t.Fatal("not a resumed transfer")
	}
	if !targetSSH.saw("mkdir -p") {
		t.Fatal("target directory not created")
	}
	if !targetSSH.saw("dd of=") {
		t.Fatal("dd transfer missing")
	}
	// P1-6: publication is a hard link (atomic, fails on an existing target)
	// followed by part cleanup — never mv, which would overwrite a file
	// created between the existence check and the publish.
	if !targetSSH.saw("ln " + targetPart + " " + targetFile) {
		t.Fatal("atomic link publish missing")
	}
	if targetSSH.saw("mv ") {
		t.Fatal("mv must never publish — it overwrites")
	}
	if !targetSSH.saw("rm -f " + targetPart) {
		t.Fatal("part cleanup missing after publish")
	}
}

// P1-6: if the final path appears between the existence check and the
// publish, the hard link fails and nothing is overwritten.
func TestBackupCopyPublishRefusesConcurrentTarget(t *testing.T) {
	sourceSSH := newScriptedRunner().on("cat "+transferFile, ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("test -e "+targetFile, ssh.Result{ExitCode: 1}).
		on("stat -c %s "+targetPart, ssh.Result{ExitCode: 1}).
		on("sha256sum "+targetPart, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  file\n"}).
		on("ln "+targetPart+" "+targetFile, ssh.Result{ExitCode: 1})
	svc, _ := newTransferService(t, sourceSSH, targetSSH, nil)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v, want conflict on the concurrent publish", err)
	}
	if !strings.Contains(err.Error(), "concurrently") || !strings.Contains(err.Error(), "nothing was overwritten") {
		t.Fatalf("err = %v, want the no-overwrite guarantee", err)
	}
	if targetSSH.saw("mv ") {
		t.Fatal("mv must never publish — it overwrites")
	}
	if result.Status == "succeeded" {
		t.Fatalf("result = %+v", result)
	}
}

// An existing, checksum-identical target file is the completion of a
// previous interrupted run: an idempotent continuation, not an overwrite.
// The published file must also be inventory-recognized.
func TestBackupCopyExistingIdenticalFileIsIdempotent(t *testing.T) {
	sourceSSH := newScriptedRunner().
		on("sha256sum "+transferFile, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  file\n"})
	targetSSH := newScriptedRunner().
		on("test -e "+targetFile, ssh.Result{ExitCode: 0}).
		on("sha256sum "+targetFile, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  file\n"})
	svc, _ := newTransferService(t, sourceSSH, targetSSH, nil)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if result.Status != "succeeded" || !result.Resumed || result.SHA256 != dataSHA(transferPayload) {
		t.Fatalf("result = %+v, want a verified idempotent continuation", result)
	}
	if targetSSH.saw("dd of=") || targetSSH.saw("ln ") {
		t.Fatal("an identical published file must not be re-transferred or re-published")
	}
	if !targetSSH.saw("pvesm list backup-dst --content backup") {
		t.Fatal("inventory recognition check missing on the idempotent path")
	}
}

func TestBackupCopyRefusesOverwrite(t *testing.T) {
	sourceSSH := newScriptedRunner().
		on("sha256sum "+transferFile, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  file\n"})
	targetSSH := newScriptedRunner().
		on("test -e "+targetFile, ssh.Result{ExitCode: 0}).
		on("sha256sum "+targetFile, ssh.Result{ExitCode: 0, Stdout: strings.Repeat("f", 64) + "  file\n"})
	svc, _ := newTransferService(t, sourceSSH, targetSSH, nil)

	_, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("err = %v, want conflict for a different existing file", err)
	}
	if targetSSH.saw("dd of=") || targetSSH.saw("ln ") {
		t.Fatal("must not transfer over or replace an existing different file")
	}
}

func TestBackupCopyHashMismatchCleansUp(t *testing.T) {
	sourceSSH := newScriptedRunner().on("cat "+transferFile, ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("test -e "+targetFile, ssh.Result{ExitCode: 1}).
		on("stat -c %s "+targetPart, ssh.Result{ExitCode: 1}).
		on("sha256sum "+targetPart, ssh.Result{ExitCode: 0, Stdout: strings.Repeat("0", 64) + "  file\n"})
	svc, _ := newTransferService(t, sourceSSH, targetSSH, nil)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v, want checksum mismatch", err)
	}
	if result.Status != "failed" {
		t.Fatalf("status = %q", result.Status)
	}
	if !targetSSH.saw("rm -f " + targetPart) {
		t.Fatal("interrupted transfer must clean up the part file")
	}
}

// P2: a preflight rejection proves nothing was executed — the reported
// status is failed, never unknown.
func TestBackupCopyValidations(t *testing.T) {
	svc, _ := newTransferService(t, newScriptedRunner(), newScriptedRunner(), nil)

	if result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: "garbage"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want invalid volid", err)
	} else if result.Status != "failed" {
		t.Fatalf("status = %q, want failed for a rejected preflight", result.Status)
	}
	if result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: "local:backup/missing.tar.zst", TargetStorage: "backup-dst"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want missing source backup", err)
	} else if result.Status != "failed" {
		t.Fatalf("status = %q, want failed for a missing source archive", result.Status)
	}
	if result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "not-dir"}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want non-dir target rejection", err)
	} else if result.Status != "failed" {
		t.Fatalf("status = %q, want failed for an unsupported target storage", result.Status)
	}
	if result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "  "}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want empty target storage rejection", err)
	} else if result.Status != "failed" {
		t.Fatalf("status = %q, want failed for an empty target storage", result.Status)
	}
}

func TestBackupCopyReportsProgress(t *testing.T) {
	sourceSSH := newScriptedRunner().on("cat "+transferFile, ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("test -e "+targetFile, ssh.Result{ExitCode: 1}).
		on("sha256sum "+targetPart, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  f\n"})
	var progress bytes.Buffer
	svc, _ := newTransferService(t, sourceSSH, targetSSH, &progress)

	if _, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"}); err != nil {
		t.Fatalf("copy: %v", err)
	}
	if !strings.Contains(progress.String(), "transferred") {
		t.Fatalf("progress output missing: %q", progress.String())
	}
}

// `pvesm path` must produce exactly one absolute path; anything else is a
// resolution failure, never a guess.
func TestResolveVolumePathRejectsUnusableOutput(t *testing.T) {
	runner := newScriptedRunner()

	runner.on("pvesm path "+transferVolid, ssh.Result{ExitCode: 1, Stderr: "storage 'local' does not support backup\n"})
	if _, err := resolveVolumePath(context.Background(), runner, transferVolid); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want unavailable for a failing pvesm path", err)
	}
	runner.on("pvesm path "+transferVolid, ssh.Result{ExitCode: 0, Stdout: "relative/path\n"})
	if _, err := resolveVolumePath(context.Background(), runner, transferVolid); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want invalid for a non-absolute path", err)
	}
	runner.on("pvesm path "+transferVolid, ssh.Result{ExitCode: 0, Stdout: ""})
	if _, err := resolveVolumePath(context.Background(), runner, transferVolid); !errors.Is(err, ErrInvalid) {
		t.Fatalf("err = %v, want invalid for empty output", err)
	}
}

// P1-1: two concurrent copies to the same archive never share a part file —
// each transfer writes its own uniquely named temporary state and cleanup
// only ever removes its own part. The second publisher loses the atomic
// hard-link race and reports a conflict; nothing is overwritten.
func TestBackupCopyConcurrentCopiesIsolatePartFiles(t *testing.T) {
	withPartToken(t)
	partA := targetFile + ".pve-cli-part-run-a"
	partB := targetFile + ".pve-cli-part-run-b"
	tokens := []string{"run-a", "run-b"}
	PartToken = func() string {
		token := tokens[0]
		tokens = tokens[1:]
		return token
	}
	t.Cleanup(func() { PartToken = func() string { return testPartToken } })

	sourceAPI, targetAPI := newTransferAPIs()
	sourceSSH := newScriptedRunner().
		on("pvesm path "+transferVolid, ssh.Result{ExitCode: 0, Stdout: transferFile + "\n"}).
		on("cat "+transferFile, ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("pvesm path "+targetVolid, ssh.Result{ExitCode: 0, Stdout: targetFile + "\n"}).
		on("test -e "+targetFile, ssh.Result{ExitCode: 1}).
		on("sha256sum "+partA, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  f\n"}).
		on("sha256sum "+partB, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  f\n"}).
		on("ln "+partA+" "+targetFile, ssh.Result{ExitCode: 0}).
		on("ln "+partB+" "+targetFile, ssh.Result{ExitCode: 1}).
		on("pvesm list backup-dst --content backup", ssh.Result{ExitCode: 0, Stdout: targetVolid + " tar.zst backup 123\n"})
	svc := NewBackupTransferService(sourceAPI, "n150", sourceSSH, targetAPI, targetSSH, nil)

	first, firstErr := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if firstErr != nil || first.Status != "succeeded" {
		t.Fatalf("first copy = %+v, %v", first, firstErr)
	}
	second, secondErr := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if !errors.Is(secondErr, ErrConflict) || !strings.Contains(secondErr.Error(), "nothing was overwritten") {
		t.Fatalf("second copy err = %v, want a no-overwrite conflict", secondErr)
	}
	if second.Status == "succeeded" {
		t.Fatalf("second copy = %+v", second)
	}
	// The losing run proves nothing was published, so its own fully
	// transferred part file must be cleaned up instead of lingering on the
	// target storage as invisible garbage.
	if !targetSSH.saw("rm -f " + partB) {
		t.Fatal("the losing publisher must clean up its own part file")
	}
	ddParts := map[string]bool{}
	for _, call := range targetSSH.calls {
		if rest, found := strings.CutPrefix(call, "dd of="); found {
			ddParts[strings.Fields(rest)[0]] = true
		}
		if rest, found := strings.CutPrefix(call, "rm -f "); found {
			if rest != partA && rest != partB {
				t.Fatalf("cleanup touched a foreign path %q", rest)
			}
		}
	}
	if !ddParts[partA] || !ddParts[partB] {
		t.Fatalf("each concurrent copy must transfer to its own part file: %v", ddParts)
	}
}

// P1-1: an orphan part file left by another (possibly still running) copy is
// never adopted: no checksum, publish, or cleanup may touch a part this run
// did not create. Only the published archive itself is reused, and only
// after a checksum verification.
func TestBackupCopyNeverAdoptsLeftoverPart(t *testing.T) {
	withPartToken(t)
	stalePart := targetFile + ".pve-cli-part-stale9"
	sourceAPI, targetAPI := newTransferAPIs()
	sourceSSH := newScriptedRunner().
		on("pvesm path "+transferVolid, ssh.Result{ExitCode: 0, Stdout: transferFile + "\n"}).
		on("cat "+transferFile, ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("pvesm path "+targetVolid, ssh.Result{ExitCode: 0, Stdout: targetFile + "\n"}).
		on("test -e "+targetFile, ssh.Result{ExitCode: 1}).
		// The directory scan still reports a full-size orphan part; a
		// matching size does not prove the file stopped growing.
		on("find /mnt/backups/dump -maxdepth 1 -type f -name "+transferName+".pve-cli-part-* -size "+fmt.Sprint(len(transferPayload))+"c", ssh.Result{ExitCode: 0, Stdout: stalePart + "\n"}).
		on("sha256sum "+stalePart, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  f\n"}).
		on("sha256sum "+targetPart, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  f\n"}).
		on("ln "+targetPart+" "+targetFile, ssh.Result{ExitCode: 0}).
		on("pvesm list backup-dst --content backup", ssh.Result{ExitCode: 0, Stdout: targetVolid + " tar.zst backup 123\n"})
	svc := NewBackupTransferService(sourceAPI, "n150", sourceSSH, targetAPI, targetSSH, nil)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if err != nil {
		t.Fatalf("copy: %v", err)
	}
	if result.Status != "succeeded" {
		t.Fatalf("status = %q, want succeeded", result.Status)
	}
	if targetSSH.saw("sha256sum " + stalePart) {
		t.Fatal("a leftover part from another run must not be checksummed by this run")
	}
	if targetSSH.saw("ln " + stalePart) {
		t.Fatal("a leftover part from another run must not be published by this run")
	}
	if targetSSH.saw("rm -f " + stalePart) {
		t.Fatal("cleanup must never touch a foreign part file")
	}
	if !targetSSH.saw("dd of=" + targetPart) {
		t.Fatal("the copy must transfer to its own part file")
	}
}

// P2: a transfer that read fewer bytes than the backup inventory reports for
// the archive (the source file was truncated mid-read) must never be
// published: both checksums can match while the archive is incomplete.
func TestBackupCopyRejectsTruncatedSource(t *testing.T) {
	withPartToken(t)
	sourceAPI, targetAPI := newTransferAPIs()
	// The inventory reports a larger archive than the source file serves.
	sourceAPI.backupRows["n150"]["local"][0].Size = uint64(len(transferPayload)) + 100
	sourceSSH := newScriptedRunner().
		on("pvesm path "+transferVolid, ssh.Result{ExitCode: 0, Stdout: transferFile + "\n"}).
		on("cat "+transferFile, ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("pvesm path "+targetVolid, ssh.Result{ExitCode: 0, Stdout: targetFile + "\n"}).
		on("test -e "+targetFile, ssh.Result{ExitCode: 1}).
		on("sha256sum "+targetPart, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  f\n"})
	svc := NewBackupTransferService(sourceAPI, "n150", sourceSSH, targetAPI, targetSSH, nil)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if err == nil || !strings.Contains(err.Error(), "refusing to publish an incomplete archive") {
		t.Fatalf("err = %v, want a truncated-source rejection", err)
	}
	if result.Status != "failed" {
		t.Fatalf("status = %q, want failed", result.Status)
	}
	if !targetSSH.saw("rm -f " + targetPart) {
		t.Fatal("the incomplete part must be cleaned up")
	}
	if targetSSH.saw("ln " + targetPart) {
		t.Fatal("an incomplete transfer must never be published")
	}
}

// P2: key host operations must check the remote exit code, not just the Go
// transport error — a failed mkdir would otherwise defer the failure into
// the middle of the transfer.
func TestBackupCopyFailsOnTargetCommandExitCode(t *testing.T) {
	withPartToken(t)
	sourceAPI, targetAPI := newTransferAPIs()
	sourceSSH := newScriptedRunner().
		on("pvesm path "+transferVolid, ssh.Result{ExitCode: 0, Stdout: transferFile + "\n"})
	targetSSH := newScriptedRunner().
		on("pvesm path "+targetVolid, ssh.Result{ExitCode: 0, Stdout: targetFile + "\n"}).
		on("test -e "+targetFile, ssh.Result{ExitCode: 1}).
		on("mkdir -p /mnt/backups/dump", ssh.Result{ExitCode: 1, Stderr: "mkdir: cannot create directory"})
	svc := NewBackupTransferService(sourceAPI, "n150", sourceSSH, targetAPI, targetSSH, nil)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if err == nil {
		t.Fatal("a failing remote mkdir must fail the copy")
	}
	if result.Status != "failed" {
		t.Fatalf("status = %q, want failed (nothing was written)", result.Status)
	}
	if targetSSH.saw("dd of=") {
		t.Fatal("no bytes may be transferred when the target directory cannot be created")
	}
}

// P2: when the archive is published but the target inventory cannot confirm
// it, the published fact must survive: the result is partial (published,
// verification unfinished), never a bare failed that invites an agent to
// clean the file up.
func TestBackupCopyPublishedArchiveInventoryFailureIsPartial(t *testing.T) {
	withPartToken(t)
	sourceAPI, targetAPI := newTransferAPIs()
	sourceSSH := newScriptedRunner().
		on("pvesm path "+transferVolid, ssh.Result{ExitCode: 0, Stdout: transferFile + "\n"}).
		on("cat "+transferFile, ssh.Result{ExitCode: 0, Stdout: transferPayload})
	targetSSH := newScriptedRunner().
		on("pvesm path "+targetVolid, ssh.Result{ExitCode: 0, Stdout: targetFile + "\n"}).
		on("test -e "+targetFile, ssh.Result{ExitCode: 1}).
		on("sha256sum "+targetPart, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  f\n"}).
		on("ln "+targetPart+" "+targetFile, ssh.Result{ExitCode: 0}).
		on("pvesm list backup-dst --content backup", ssh.Result{ExitCode: 1, Stderr: "storage 'backup-dst' is busy\n"})
	svc := NewBackupTransferService(sourceAPI, "n150", sourceSSH, targetAPI, targetSSH, nil)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if err == nil {
		t.Fatal("an unverified inventory must fail the copy")
	}
	if result.Status != "partial" {
		t.Fatalf("status = %q, want partial (published, verification unfinished)", result.Status)
	}
	if result.SHA256 == "" {
		t.Fatal("the published checksum must be reported")
	}
}

// P2: the idempotent reuse of an identical published file keeps the same
// rule — a target inventory that cannot confirm the archive leaves the
// result partial, not a bare failed on a file that demonstrably exists.
func TestBackupCopyExistingFileInventoryFailureIsPartial(t *testing.T) {
	withPartToken(t)
	sourceAPI, targetAPI := newTransferAPIs()
	sourceSSH := newScriptedRunner().
		on("pvesm path "+transferVolid, ssh.Result{ExitCode: 0, Stdout: transferFile + "\n"}).
		on("sha256sum "+transferFile, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  f\n"})
	targetSSH := newScriptedRunner().
		on("pvesm path "+targetVolid, ssh.Result{ExitCode: 0, Stdout: targetFile + "\n"}).
		on("test -e "+targetFile, ssh.Result{ExitCode: 0}).
		on("sha256sum "+targetFile, ssh.Result{ExitCode: 0, Stdout: dataSHA(transferPayload) + "  f\n"}).
		on("pvesm list backup-dst --content backup", ssh.Result{ExitCode: 1, Stderr: "storage 'backup-dst' is busy\n"})
	svc := NewBackupTransferService(sourceAPI, "n150", sourceSSH, targetAPI, targetSSH, nil)

	result, err := svc.Copy(context.Background(), BackupCopyOptions{Volid: transferVolid, TargetStorage: "backup-dst"})
	if err == nil {
		t.Fatal("an unverified inventory must fail the copy")
	}
	if result.Status != "partial" {
		t.Fatalf("status = %q, want partial (identical file present, verification unfinished)", result.Status)
	}
}
