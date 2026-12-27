# Optional object storage for workspace checkpoints

The standard deployment keeps checkpoints in MySQL. Use this option to move the large parts of streamed checkpoints into a private S3-compatible bucket. The run, manifest, permissions, lease, small parts and legacy inline archives stay in MySQL. This option leaves artifacts, logs, previews, Git checkouts and attachments alone.

## Before enabling uploads

1. Back up MySQL and test recovery. Upgrade **every API and worker** before writing any objects. Older binaries cannot read external parts. Startup adds two nullable metadata columns and a cleanup table. Sites that provision schema changes separately can apply [059_checkpoint_objects.sql](../migrations/059_checkpoint_objects.sql) first.
2. Use a private bucket with a prefix dedicated to one installation. Disable automatic expiration for that prefix. A current checkpoint can be older than any retention window. Keep object versions or an independent object backup for at least the database recovery window. Never connect a restored copy of the database to production deletion credentials.
3. Grant the platform permission to write and read objects under that prefix. Grant deletion only to a maintenance process that actually runs cleanup. Use the bucket's encryption and access policies. Restrict the credential file to the platform user and keep it outside the checkout, workspace roots, shared volumes, agent home directories and image build context. Do not put secrets in the environment. Use isolated execution hosts for untrusted code.
4. Start in `drain` mode. Validate the setup on a disposable deployment with the same storage provider, region and policies, including a real save and restore. Keep the destination stable once uploads begin. An endpoint, bucket or prefix change prevents old objects from being resolved. Migrate them back to SQL before changing destinations.

## Configuration

The optional [Compose overlay](../compose.checkpoints.yaml) mounts a JSON secret file from the absolute host path in `LOOPFORGE_S3_SECRET_FILE`. Include the overlay on each deployment or upgrade that must read these objects. A non-Compose platform reads `AGENTFLOW_S3_CREDENTIALS_FILE` directly. Supply string fields `accessKey` and `secretKey` and optionally `sessionToken`. Rotate temporary credentials before expiry. Configure separate worker deployments the same way. Leave Runner service environments unchanged.

| Platform variable | Value |
|---|---|
| `AGENTFLOW_S3_ENDPOINT` | Full HTTPS service URL without bucket, path or credentials. Omitting it disables the backend. Plain HTTP is accepted only for numeric loopback tests. |
| `AGENTFLOW_S3_REGION` | Signing region for the bucket. |
| `AGENTFLOW_S3_BUCKET` | Existing private bucket. The platform never creates it. |
| `AGENTFLOW_S3_PREFIX` | Default `loopforge`. Use letters, digits, underscores and hyphens, with slashes between segments. |
| `AGENTFLOW_S3_STYLE` | `path` by default, or `dns` for virtual-host addressing. |
| `AGENTFLOW_S3_MODE` | `write` uploads eligible parts. `drain` keeps new saves in MySQL while allowing reads and restoration. The overlay starts in `drain`. A configured non-Compose endpoint defaults to `write`. |
| `AGENTFLOW_S3_MIN_BYTES` | Per-part threshold in bytes, from 1 to 4194304. Default 1048576. The last part can be smaller. |

For Amazon S3 use the regional HTTPS endpoint with virtual-host addressing. For Tencent COS use `dns`, the full bucket name including APPID, the bucket region and the regional service endpoint such as `https://cos.ap-guangzhou.myqcloud.com`. See [COS S3-compatible configuration](https://cloud.tencent.com/document/product/436/41284). Verify the provider and temporary credential support before rollout. The COS request-shape tests do not contact the cloud.

```sh
docker compose -f compose.yaml -f compose.checkpoints.yaml --profile platform config --quiet
docker compose -f compose.yaml -f compose.checkpoints.yaml --profile platform up -d platform
```

Each upload uses a new immutable key. The platform reads it back and verifies size and SHA-256 before publishing under the workspace lease. This costs an extra read per uploaded part. Check network and storage costs and checkpoint latency. A failed write leaves the previous manifest intact. A missing, damaged or unreachable object causes an explicit restore error. Restore access before reclaiming the original workspace.

## Inspect, offload and roll back

Use `/app/bin/loopforge-checkpoints` in the platform container, or build `./cmd/loopforge-checkpoints` and set the platform MySQL DSN and storage settings for that command. Without `-apply` every operation is read-only. Reports cover currently published **streamed chunks**. SQL bytes refer to chunk content and exclude inline archives, metadata, free pages and binlogs. Moving content can let MySQL reuse space without shrinking existing files. Database updates can temporarily increase binlog usage.

```sh
loopforge-checkpoints -action report
loopforge-checkpoints -action offload -limit 10
loopforge-checkpoints -action offload -limit 10 -apply
```

Use `write` for offload. Each command handles up to 100 parts, 25 by default. Repeat small batches until nothing is eligible. A mixed SQL/object checkpoint remains readable. The CLI checks that the generation and token still match when switching each part.

For rollback, first set `drain` on every writer while keeping the same destination and credentials. Check free MySQL space. Preview and then restore until the **global** report shows `objectParts` equal to zero. If counts disagree, check for other destinations. Verify a real workspace restore before removing storage settings or reverting to an older build.

```sh
loopforge-checkpoints -action restore -limit 10
loopforge-checkpoints -action restore -limit 10 -apply
loopforge-checkpoints -action report
```

## Expired objects

Cleanup is explicit. It processes only scheduled entries at the configured destination, without listing the bucket. Failed or abandoned uploads are eligible after 24 hours. Replaced and deleted checkpoint parts have a seven-day grace period. The command reserves expired entries, rechecks the live manifest and retries a failed deletion on a later invocation after ten minutes. Preview and check backups before applying. Keep old objects longer if the recovery window requires it. A versioned bucket can retain older versions after deletion.

```sh
loopforge-checkpoints -action gc -limit 25
loopforge-checkpoints -action gc -limit 25 -apply
```
