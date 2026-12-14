# Runner resources

Open **Execution machines → Resources** on a machine card. Platform administrators can select a registered platform Runner or the API process's local workspace manager. A personal machine is visible to its owner. Sharing a Runner with a project does not grant inventory access. Separate workers with private Docker daemons and no registered Runner are outside this view.

## Reading a sample

- The machine card counts running workflows. The panel counts Runner tasks by state, with leased and running tasks consuming execution slots. Cleanup tasks appear separately from queued business work.
- One checkout can own a main container and companion containers. Each shows its Docker state, ID, start of lifetime, CPU and memory when available. The checkout state comes from the control plane. A running Docker container can be waiting for a task.
- Use **Measure disk usage** for Docker writable layer bytes and logical workspace file sizes. These omit shared image layers and do not predict the exact space returned to the filesystem. Refresh without this option avoids recursive measurement. Disk capacity is for the primary workspace filesystem.
- Samples are requested on demand. Use the timestamp to judge freshness. A dash means unavailable or unmeasured. Linux host CPU, load and memory come from procfs. Container stats use the local Docker CLI. A partial sample can indicate missing permissions, an unavailable Docker daemon or a concurrent container transition.
- Search by run, project, user or container. Sort by resource usage or idle time. Last use combines workflow updates, checkpoint activity and the Runner’s sandbox activity when available. It is an estimate. Resources without matching ownership metadata are read-only.

## Reclaiming resources

Select eligible groups after filtering, or use a row action. Confirmation applies to the entire checkout group. The server rechecks the target and revision for each request. Partial batch completion is reported individually in history.

1. **Release containers** keeps workspace files. Browser state and changes made only to container layers are lost. A queued node can recreate its sandbox. The Runner checks the current container IDs and workspace fences before releasing a group. For a local workspace the server still enforces the revision, edit window, checkpoint lease and active-node guards, but an explicit administrator release does not wait out the automatic idle period (30 minutes after a finished run, 2 hours for a waiting one); those idle periods only gate the background sweep.
2. **Archive & clean** is for administrators. A manual retry bypasses automatic checkpoint retry backoff, retains the normal idle, lease, revision and active workflow protections, and queues durable cleanup on a remote Runner only after successful checkpointing. If the archive is too large, files remain in place.
3. **Discard files** requires an administrator, an existing failed archive, an idle checkout and a second confirmation by typing the Run ID. It permanently removes unarchived changes. There is no bulk discard action. An earlier checkpoint may contain an older version.

History shows the latest 100 records. A queued request only indicates dispatch. The Runner’s cleanup event records its actual outcome. If the connection drops, refresh before retrying.

Upgrade both the API and Runner to use the control operation. No inbound Runner port is required. The additive table is included in auto-migration. For installations with manually managed DDL, see [migration 059](../migrations/059_runner_resource_events.sql).

For a local integration test with a Docker daemon and a cached `alpine:3.22` image, run `LOOPFORGE_RESOURCE_DOCKER_TEST=1 go test ./internal/runner -run TestResourceInventoryDocker -count=1`. The test uses a temporary checkout and removes its own disposable containers.

## Ownership and teardown

The machine inventory loads on demand. The initial pass reads container state,
CPU and memory. Disk usage requires a separate request. A partial sample or
a missing value does not mean zero usage. Changing machines cancels old requests.

A Runner only attributes binds mounted at `/workspace` from the checkout
`runs/<owner>/workspace` under a configured root. A child LOOP may have
another container on that bind. The console blocks a shared or unrecognized
group, including a child whose ID starts with the parent's ID. For manual
release the server checks the full set again and removes containers by the
approved Docker IDs. Reused names and newly created companions are excluded.
The operation keeps tagged images. Image retention belongs to the host cache policy.

The engine checks descendant nodes, terminal sessions, queued or running
tasks, assistant turns and checkpoint leases. The database repeats the durable
activity check under a lock before claiming a checkout. A failed teardown
resets the claim only on its own revision. A queued remote cleanup still
needs the owner Runner to acknowledge completion.

Set `AGENTFLOW_WORKSPACE_IDLE_TIMEOUT` on the platform for the checkpoint
idle period. The default is one hour. This period applies to a failed
checkpoint before an administrator can explicitly discard its files.
It is independent of the lifetime of an idle Docker container. See
[the deployment checks](upgrade-runtime.zh-CN.md) for indexes and upgrades.
