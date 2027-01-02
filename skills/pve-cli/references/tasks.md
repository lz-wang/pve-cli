# Tasks and results

Keep the full UPID and the original profile. Use the actual task ID for `$UPID`. Quote it to preserve special characters.

```sh
pve --profile lab task ls --node node-a --status running -o json
pve --profile lab task get "$UPID" -o json
pve --profile lab task log "$UPID" --tail 100 -o json
pve --profile lab task wait "$UPID" --wait-timeout 10m -o json
pve --profile lab operation inspect "$UPID" --node node-a --type lxc --vmid 201 -o json
```

These queries do not resubmit the task. A VMID can refer to a different guest later. Compare the original identity, task log, and current inventory. Report uncertainty if the guest is absent or the evidence conflicts.

## Interpret an operation

| Status | Next step |
|---|---|
| `submitted` | Track the original UPID. Submission alone does not prove completion. |
| `succeeded` | Read warnings and verify effective state. A synchronous change may have no UPID. |
| `failed` | Check logs and resources for changes that already took effect. |
| `unknown` | Check the UPID. Without one, compare timestamps, inventory, and target state. Avoid further changes until the outcome is clear. |
| `cancel_requested` | Check again. The request does not prove termination. |
| `partial` or `warning` | Inspect each workflow stage. Identify remaining resources and incomplete checks. |

## Interpret warnings and timeouts

Task rows use `running`, `ok`, `error`, and `unknown`. The current source treats a completed task with `WARNINGS: N` as successful for a positive integer N. Task rows retain `exit_status`. An operation result can include `warning`.

Version 3.5.0 can report these completions as failures. Check the terminal log marker and actual resource state. Never repeat an operation solely because of this warning. A warning embedded in an error message does not establish success.

Use `--wait` where supported. A timeout or Ctrl+C ends local waiting only. Before `task cancel`, verify the task is running and assess the effects of interruption. Obtain approval if cancellation could cause irreversible loss. Observe the final state.

## Interpret exit codes

| Code | Meaning |
|---|---|
| 0 | Success. Review any warnings. |
| 1 | Confirmed failure or a failed strict check. |
| 2 | Invalid arguments or configuration. |
| 3 | API authentication, permissions, connectivity, or availability problem. |
| 4 | Missing, ambiguous, or conflicting resource. |
| 5 | Unconfirmed final outcome. |

Read any structured result even after a nonzero exit. For `lxc exec`, check `error_type` and the remote exit code. A local timeout cannot prove remote termination.
