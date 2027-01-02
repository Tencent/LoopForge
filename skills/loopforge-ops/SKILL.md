---
name: loopforge-ops
description: Install, start, upgrade, and manage a LoopForge Docker deployment with ./start.sh. Use for first-run setup, logs/stop/restart/pull, GHCR mirrors, offline image transfer, source builds, and common .env ports. Not for writing platform Go/web code (use loopforge-develop).
---

# LoopForge install and operations

Grounded in the repository `README.md`, `docs/deployment.md`, and `./start.sh` usage. Prefer these commands over inventing Compose flags.

## Prerequisites

- Git, Docker, Compose plugin, Python 3, and curl (the installer can offer to install missing pieces).
- Internet access for package and image downloads unless using offline mode.
- Set `LOOPFORGE_YES=1` to accept installation prompts in unattended runs. It does not bypass OS permissions; run `sudo -v` first when Docker needs sudo.

## Install or start

From a clone of this repository:

```bash
git clone https://github.com/Tencent/LoopForge.git
cd LoopForge
./start.sh
```

`./start.sh` is the same path as `bash scripts/install.sh`. It pulls the GHCR image pinned in `compose.yaml` (do not invent a different tag), creates MySQL and platform services, writes `.env` secrets when missing, and seeds built-in sandboxes, starter LOOPs, and the welcome project.

Open the address printed by the installer. Default listen address is `0.0.0.0:8090`. The first account becomes the administrator. Restrict exposure until that account exists.

### Ports and bind before first run

Set in the environment before the first run (or edit `.env` later):

- `AGENTFLOW_HTTP_PORT` — HTTP port (default `8090`)
- `LOOPFORGE_MYSQL_PORT` — host MySQL port when published
- `LOOPFORGE_BIND` — bind address (`0.0.0.0` by default; use `127.0.0.1` for local-only)
- `LOOPFORGE_PUBLIC_URL` — optional; only changes the printed access URL

Existing nonempty `.env` values take precedence over later pin changes.

## Lifecycle commands

Exact `./start.sh` subcommands (from the script usage line):

| Command | Effect |
| --- | --- |
| `./start.sh` | Install or start in the background |
| `./start.sh logs` | Follow platform logs (`logs` accepts an optional service name) |
| `./start.sh stop` | Stop containers; keep data volumes |
| `./start.sh down` | Remove containers; keep data volumes |
| `./start.sh restart` | Restart the platform container |
| `./start.sh pull` | Refresh images and recreate changed containers |
| `./start.sh migrate-sandboxes` | Apply migration 041 while the platform is stopped |
| `./start.sh dev` | Build this checkout (`compose.dev.yaml`) and start it |
| `./start.sh release` | Switch a source build back to the published image |
| `./start.sh export-images <tar>` | Export images for offline transfer |
| `./start.sh load-images <tar>` | Load images on a target host |

Do not invent subcommands such as `status` or `upgrade`.

## Image registry and mirrors

When `ghcr.io` is slow, `./start.sh` and `./start.sh pull` time `ghcr.io` against `ghcr.nju.edu.cn`. Nanjing is used only when its manifest digest matches the digest just read from ghcr.io; otherwise stay on `ghcr.io`.

```bash
./start.sh
MIRROR=ghcr.io ./start.sh
MIRROR=ghcr.nju.edu.cn ./start.sh pull
```

- `MIRROR` is not written to `.env`.
- A Docker `registry-mirrors` entry such as `https://docker.nju.edu.cn` only accelerates Docker Hub and is **not** a valid `MIRROR` value.
- Override the platform image only with `LOOPFORGE_IMAGE` (for example an `@sha256:` digest). Saved `.env` overrides take precedence.

## Source build vs published image

```bash
./start.sh dev       # build loopforge-platform:local from this checkout
./start.sh release   # return to the published image pin
```

`./start.sh pull` does not rebuild a source install; run `./start.sh dev` again after updating the checkout.

## Offline transfer

On a networked host:

```bash
./start.sh export-images loopforge-images.tar
```

On the target:

```bash
./start.sh load-images loopforge-images.tar
LOOPFORGE_OFFLINE=1 ./start.sh
```

`LOOPFORGE_OFFLINE=1` is saved in `.env`. Set it to `0` to resume online pulls. Still apply any release-required manual SQL migrations from `migrations/` before or as the release notes require.

## After install

1. Create the admin account in the UI.
2. Add a model API key.
3. Connect a repository (GitHub token and/or [Git SSH](../../docs/deployment.md#git-repositories-over-ssh) for other hosts).
4. Choose a LOOP or chat with Main Bot.

For GitLab, Gitea, Gogs and similar hosts, SSH handles clone/fetch/push; PR/MR and Issue automation needs a hosting API token or a separately configured MCP — do not claim GitHub-only APIs work for those hosts.

## Safety notes agents must not skip

- Docker socket access is root-equivalent on the host. Only trusted operators should hold accounts.
- Bound repositories can start commands or MCP servers inside sandboxes via their own `AGENTS.md` / `.mcp.json` / agent config. Bind only trusted repos.
- Do not invent `AGENTFLOW_LOCAL_SANDBOX` or unisolated sandbox types; they are gone.
- Schema/data migrations live as numbered SQL under `migrations/`; do not add startup `ensure*`/`seed*` self-heal paths in production code.

## Related docs

- [Deployment](../../docs/deployment.md)
- [Conversation workspaces](../../docs/conversation-workspaces.md)
- [Architecture](../../docs/architecture.md)
