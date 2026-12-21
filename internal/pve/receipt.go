package pve

import (
	"context"
	"encoding/hex"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/lz-wang/pve-cli/v3/internal/output"
)

func receipt(node, source, target string) *output.BackupReceipt {
	return &output.BackupReceipt{SourceNode: node, SourceVolid: source, TargetVolid: target, Kind: inferBackupKind(source), VMID: inferBackupVMID(0, source), RecordedAt: time.Now().Unix(), Origin: "archive_only", Verification: "unknown", RestoreStatus: "unknown"}
}

func attachTask(r *output.BackupReceipt, task, name string) {
	r.BackupUPID = task
	info, e := ParseUPID(task)
	if e == nil && info.Node == r.SourceNode && info.Type == "vzdump" && info.ID == fmt.Sprint(r.VMID) && name == path.Base(r.SourceVolid) {
		r.Origin = "task_log"
	}
}

// CreationReceipt never selects an archive by timestamp. An asynchronous
// submission can only supply a task reference until PVE reports completion.
func CreationReceipt(ctx context.Context, b BackupReader, profile string, v output.BackupResult, runner CommandRunner, sshNode string) *output.BackupReceipt {
	r := receipt(v.Node, "", "")
	r.SourceProfile = profile
	r.TargetProfile = profile
	r.TargetNode = v.Node
	r.Kind = v.Kind
	r.VMID = v.VMID
	r.BackupUPID = v.Task
	r.Origin = "unknown"
	if v.Status != "succeeded" {
		return r
	}
	name := archiveNameFromTaskLog(ctx, b, v.Task)
	if name == "" || inferBackupKind(name) != v.Kind || inferBackupVMID(0, name) != v.VMID {
		return r
	}
	vol := v.Storage + ":backup/" + name
	rows, e := b.Backups(ctx, v.Node, v.Storage)
	if e != nil {
		return r
	}
	for _, row := range rows {
		if row.Node == v.Node && row.VolID == vol && row.Kind == v.Kind && row.VMID == v.VMID {
			r.SourceVolid = vol
			r.TargetVolid = vol
			r.Bytes = row.Size
			attachTask(r, v.Task, name)
			if sum, e := archiveDigest(ctx, b, runner, sshNode, v.Node, vol); e == nil {
				r.SHA256 = sum
				r.Verification = "recorded"
			}
			break
		}
	}
	return r
}

func archiveDigest(ctx context.Context, b BackupReader, runner CommandRunner, bound, node, vol string) (string, error) {
	storage, _, e := validateDeletableArchive(vol)
	contract, ok := b.(BackupStorageContract)
	if e != nil || !ok || runner == nil || node == "" || bound != node || contract.VerifyBackupStorage(ctx, storage) != nil {
		return "", ErrUnavailable
	}
	file, e := resolveVolumePath(ctx, runner, vol)
	if e != nil {
		return "", e
	}
	sum, e := remoteChecksum(ctx, runner, file)
	if e != nil {
		return "", e
	}
	if _, e = hex.DecodeString(sum); e != nil {
		return "", ErrInvalid
	}
	return strings.ToLower(sum), nil
}

func VerifyReceipt(ctx context.Context, b Backend, profile string, r output.BackupReceipt, runner CommandRunner, bound string, hash bool, maxAge time.Duration) (output.ReceiptCheck, error) {
	check := output.ReceiptCheck{Profile: profile, Node: r.TargetNode, Volid: r.TargetVolid, Status: "unknown", Inventory: "unknown", Content: "unknown", Independence: "unknown", RecordedRestore: "unknown"}
	storage, sub, e := validateDeletableArchive(r.TargetVolid)
	_, src, se := validateDeletableArchive(r.SourceVolid)
	now := time.Now()
	validTarget := r.TargetProfile == profile && profile != "" && evidenceNode.MatchString(r.TargetNode)
	validSource := r.SourceProfile != "" && evidenceNode.MatchString(r.SourceNode)
	validArchive := e == nil && se == nil && sub == src && r.Bytes > 0 && r.Kind == inferBackupKind(r.TargetVolid) && r.VMID > 0 && r.VMID == inferBackupVMID(0, r.TargetVolid)
	if !validTarget || !validSource || !validArchive || r.RecordedAt <= 0 || r.RecordedAt > now.Unix() || maxAge < 0 {
		return check, fmt.Errorf("%w: inconsistent or incomplete receipt", ErrUncertain)
	}
	if maxAge > 0 && now.Sub(time.Unix(r.RecordedAt, 0)) > maxAge {
		return check, fmt.Errorf("%w: expired receipt", ErrUncertain)
	}
	rows, e := b.Backups(ctx, r.TargetNode, storage)
	if e != nil {
		return check, ErrUncertain
	}
	count := 0
	for _, row := range rows {
		if row.VolID != r.TargetVolid {
			continue
		}
		count++
		if count > 1 || row.Node != r.TargetNode || row.Kind != r.Kind || row.VMID != r.VMID || row.Size != r.Bytes {
			check.Inventory = "conflict"
			return check, ErrConflict
		}
	}
	if count == 0 {
		check.Inventory = "not_visible"
		return check, ErrUncertain
	}
	check.Inventory = "present"
	if st, e := b.Storage(ctx, r.TargetNode, storage); e == nil && st.Shared {
		check.Independence = "shared_storage"
	} else if r.SourceNode == r.TargetNode && r.SourceProfile == profile {
		check.Independence = "same_node"
	}
	if info, e := ParseUPID(r.RestoreUPID); e == nil && info.Node == r.TargetNode && info.ID == fmt.Sprint(r.RestoreVMID) && r.RestoreVMID > 0 && ((r.Kind == "vm" && info.Type == "qmrestore") || (r.Kind == "lxc" && info.Type == "vzrestore")) {
		switch r.RestoreStatus {
		case "succeeded", "failed", "submitted":
			check.RecordedRestore = r.RestoreStatus
		}
	}
	if hash {
		digest, e := hex.DecodeString(r.SHA256)
		if e != nil || len(digest) != 32 || (r.Verification != "matched" && r.Verification != "recorded") {
			return check, fmt.Errorf("%w: no recorded SHA-256", ErrUncertain)
		}
		sum, e := archiveDigest(ctx, b, runner, bound, r.TargetNode, r.TargetVolid)
		if e != nil {
			return check, fmt.Errorf("%w: cannot hash archive on bound SSH node", ErrUncertain)
		}
		if !strings.EqualFold(sum, r.SHA256) {
			check.Content = "mismatch"
			check.Status = "failed"
			return check, ErrConflict
		}
		check.Content = "matched"
	}
	check.Status = "succeeded"
	return check, nil
}
