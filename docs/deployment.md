# Deployment

## Native development

`bash scripts/dev.sh` explicitly configures local secrets, starts only this checkout's database service (PostgreSQL by default, see [Database](#database)), builds the platform, provisions the `admin` account, runs `scripts/install-schema-extensions.sh` (the baseline and seed of the selected database), and starts the server on port 8090. Existing catalog definitions are preserved (`ON CONFLICT DO NOTHING` on PostgreSQL, `INSERT IGNORE` on MySQL). Keep `.env`, `.local/` and database volumes outside version control.

For a native installation, use Node.js 22+ on the API host and install the CLI you plan to use (for Kiro CLI, `kiro-cli` logged in on the API host, see [Kiro CLI](#kiro-cli)). Example with Codex:

```bash
npm install --global @openai/codex@0.162.1
codex --version
```

Configure the CLI's credential in personal settings. If you select CodeBuddy, use its network environment and put its binary on PATH or set `AGENTFLOW_CODEBUDDY_BIN`. The production image bundles Codex, DeepSeek Harness and, by default, CodeBuddy. If an on-demand CLI is missing, the conversation shows the installation action. LOOP sandboxes that use the published image share the first-use installation for Claude Code, OpenCode, Kimi Code and Pi. Connected runners manage their own CLI installations.

WeCom notifications require `wecom-cli` on the platform service's PATH. The platform image built from this Dockerfile includes `@wecom/cli@1.3.4` (and the Feishu `lark-cli`, `@larksuite/cli@1.0.100`); published images gain it with the next release. For a native installation, install it separately with `npm install --global @wecom/cli@1.3.4`, ensure system CA certificates are installed, and verify `wecom-cli --version` as the service user. Configuring a WeCom bot is still required to send notifications.

Set `AGENTFLOW_MANAGED_CLI_ROOT` to a persistent absolute directory to enable the daily CLI updater on platform processes that execute runs (`worker` or `all`). By default it checks Claude Code, CodeBuddy, and Codex. Set `AGENTFLOW_MANAGED_CLIS` to the full comma-separated list you want to update, for example `claude-code,codebuddy,codex,pi`. The additional provider IDs are `agy`, `cursor`, `dsh`, `kimi`, `opencode`, and `pi`. The updater ignores empty entries, including trailing commas. A list with no names uses the default, and any unknown ID rejects the update. This list applies to scheduled checks, the bulk CLI update command, and managed CLI updates on Runners. Existing installations and rollback remain available. Set the same list on API and worker processes that share a managed root. The API uses the list when resolving CodeBuddy and workers claim the daily check once per root.

The updater checks upstream metadata daily and downloads an eligible release when needed. It verifies npm package integrity using Subresource Integrity (SRI) before running npm lifecycle scripts. Antigravity archives are checked against the official manifest's SHA512. The official Cursor installer supplies a versioned URL without a content checksum. Cursor download integrity relies on TLS and a matching strong ETag, an opaque identifier from the archive server. [Cursor install script](https://cursor.com/install)

Workers need access to the sources for the selected CLIs and can configure `HTTPS_PROXY` when needed. The updater reports download failures per provider.

All candidates pass a 24-hour observation window and a version and CLI argument check before activation. The updater keeps installed versions on disk for rollback and workflow pins, so storage use grows as it installs releases. Before enabling additional providers, back up the managed root if you plan to roll back the platform release. Older platform versions accept inventories containing the original three providers. Restore the compatible backup at the original absolute path to preserve recorded executable paths. After a CLI rollback, automatic updates wait for a release newer than the rejected version.

For native execution, the platform prefers explicit binary overrides, then the managed inventory. Platform-owned native workflows pin the inventory within their managed root. A worker that adopts a run can reuse its pin when it accesses the same persistent managed directory at the same absolute path with compatible binaries. Workers with separate roots resolve the CLI from their own inventory.

The updater keeps observations of Cursor and Antigravity releases across daily checks so each release can age even while the vendor keeps publishing. Docker sandboxes use the CLI supplied by their image or sandbox installer. ZCode uses the executable supplied by the deployment.

A conversation workspace on a custom Dockerfile without Node.js, npm or Python 3 uses the platform's own copies. On first use the platform copies its Node.js, npm and a relocatable Python into `$LOOPFORGE_DATA_DIR/cli/toolchain/<build>/`, plus each bundled CLI (CodeBuddy, Codex, DeepSeek Harness) the first time a sandbox needs it, and mounts the directory read-only at the end of the sandbox `PATH`. Tools the image ships take precedence. Only glibc images of the platform's architecture use it; Alpine (musl) images need their own Node.js, npm and Python 3. A new platform build creates a new directory and leaves the previous ones in place: after an upgrade, delete the other `cli/toolchain/<build>/` directories (about 200 MB each plus the CLIs copied into them).

Stop the foreground service with Ctrl-C. Start it again with the same command. Database data stays in its Compose volume. `docker compose stop postgres` (or `mysql`) stops the database without deleting it.

Use `AGENTFLOW_DATABASE_DSN` (or the `-database-dsn` flag) for your own database: a go-sql-driver MySQL DSN, or a `postgres://` URL for PostgreSQL. `AGENTFLOW_MYSQL_DSN` and `-mysql-dsn` remain supported aliases. A fresh account command or server connection creates missing schema objects. Apply existing-installation data migrations individually after reviewing their prerequisites; do not blindly replay all historical migrations against a new database.

## Database

New installations use PostgreSQL. MySQL is still supported and is chosen once, on the first run:

```bash
./start.sh                           # PostgreSQL (default)
LOOPFORGE_DATABASE=mysql ./start.sh  # MySQL
```

`scripts/configure.sh` records the choice as `LOOPFORGE_DATABASE` in `.env`, together with the database password and two DSNs: `LOOPFORGE_COMPOSE_DSN` for the platform container (`postgres:5432` or `mysql:3306` on the Compose network) and `AGENTFLOW_DATABASE_DSN` for a process on the host (`scripts/dev.sh`, `loopforge-account`). `compose.yaml` defines both database services under the Compose profiles `postgres` and `mysql`; `./start.sh` and the scripts pass `--profile "$LOOPFORGE_DATABASE"`, so only that one runs. Each has its own volume, `postgres-data` or `mysql-data`. `.env` also sets `COMPOSE_PROFILES` to the database, so a plain `docker compose up -d`, `ps` or `down` includes it as before. A `--profile` flag replaces that list: name the database too, as in `docker compose --profile platform --profile postgres ps`. A command that names the service, such as `docker compose exec -T postgres psql -U loopforge loopforge`, needs no profile.

The bundled PostgreSQL is `postgres:17` (Debian), the image CI tests the repository against. It is initialized with `POSTGRES_INITDB_ARGS=--encoding=UTF8 --locale=C.UTF-8`, so the `loopforge` database is UTF8 with `C.UTF-8` collation and ctype. It listens on `127.0.0.1:35432` (`LOOPFORGE_POSTGRES_PORT`); MySQL keeps `127.0.0.1:33315` (`LOOPFORGE_MYSQL_PORT`).

For your own PostgreSQL server, create the database as [migrations/postgres/README.md](../migrations/postgres/README.md#建库要求) describes: PostgreSQL 12 or later, `ENCODING 'UTF8' LC_COLLATE 'C.UTF-8' LC_CTYPE 'C.UTF-8' TEMPLATE template0`. Alpine images report `datcollate = C` for the same request; both sort by byte. Then set `AGENTFLOW_DATABASE_DSN=postgres://user:password@host:5432/loopforge?sslmode=...`, start the platform once so gorm creates the tables, and apply `migrations/postgres/001_baseline_extensions.sql` and `migrations/postgres/seed/*.sql` in that order.

**Existing MySQL installations keep MySQL.** A `.env` written before PostgreSQL became the default has no `LOOPFORGE_DATABASE`. The first `./start.sh`, `./start.sh pull` or `bash scripts/install.sh` after updating adds `LOOPFORGE_DATABASE=mysql` and `LOOPFORGE_COMPOSE_DSN`, prints that it is keeping MySQL, and changes no secret or data. Nothing else is needed. LoopForge does not migrate data from MySQL to PostgreSQL, and there is no conversion script. A PostgreSQL installation starts empty.

Changing `LOOPFORGE_DATABASE` in `.env` later rewrites only the two DSNs on the next run and starts the other database empty, next to the old volume. Do it only on an installation without data you want to keep.

Upstream `ghcr.io/tencent/loopforge` images, 0.4.0 included, predate PostgreSQL support and read only `AGENTFLOW_MYSQL_DSN`. Do not point `LOOPFORGE_IMAGE` at one of them on a PostgreSQL installation.

## Choosing an executor

- The model pickers for requirement clarification, Bot replies, LOOP notification reports, run evaluation, and scheduled AI tasks accept models from the supported CLIs. API clients can send `codex:<model>`, `claude-code:<model>` or another CLI-prefixed model ID. Legacy bare model IDs remain CodeBuddy IDs. An omitted model or bare `default` uses the execution account's personal default when available. The existing CodeBuddy default takes precedence in the fallback order. A concrete model is passed unchanged to its CLI.
- A new chat can also resolve a bare model ID that appears in exactly one configured personal CLI catalog when no personal or permitted shared CodeBuddy selection applies. Passing the CLI explicitly avoids ambiguity. Asset evolution proposals use the requester's personal CLI credentials. LOOP optimization can use an allowed shared CodeBuddy model when the selection permits it.
- In **Personal configuration**, add Git credentials for each repository host and executor credentials for each CLI you use. Git selects credentials by the repository protocol, host, and port. The first configured executor becomes the personal default. You can change it and choose a default model, reasoning effort, and chat approval mode. CodeBuddy accepts an optional Base URL alongside its network environment. Leave the URL blank to use the environment's official endpoint. A custom CodeBuddy URL on a remote execution machine requires Runner 0.11.2 or later.
- Clarification uses the assignee's credentials, falling back to the project owner when unassigned. Bot replies use the bound sender, reports use the responsible account on the run, and evaluation uses the requesting account. Assisted approval uses the turn's CLI and selected model.
- LOOP roles and static previews can each select a CLI. Built-in delivery templates and unpinned roles inherit the responsible user's executor. Older roles and previews with a concrete model but no executor retain their CodeBuddy interpretation.
- In the personal Codex model catalog, set a context size in tokens for a custom model that requires it. A blank field uses Codex's default. The setting applies to personal API-key executions of that model.
- Set `AGENTFLOW_BASELINE_ALIGN_EXECUTOR=codex` on the platform to run the scheduled baseline conflict resolver with Codex. The setting takes a built-in executor ID, including `claude` for Claude Code. The resolver defaults to CodeBuddy when this setting is empty. New runs record the configured executor in their snapshot.
- To omit CodeBuddy from a source build, pass `--build-arg CODEBUDDY_PACKAGE=` to Docker or prefix the development Compose build with `CODEBUDDY_PACKAGE=`. Use that image as `AGENTFLOW_ISOLATED_IMAGE` for platform sandboxes. Without a shared image, set `AGENTFLOW_SKIP_CODEBUDDY_INSTALL=1` for the built-in fallback Dockerfile. Custom Dockerfiles manage their own packages. With that flag the default managed CLI list also omits CodeBuddy. Set `AGENTFLOW_MANAGED_CLIS` to manage an explicit list of providers.
- Tracker MCP authentication uses explicit catalog headers or the deployment's `AGENTFLOW_MCP_TOKEN`. Project-scoped trackers use their own MCP authorization headers.
- Set `AGENTFLOW_GONGFENG_HOST` to the managed Git host (hostname and optional HTTPS port) to enable its repository and merge request links and token checks. Gongfeng OAuth also needs its application credentials and callback. Existing OAuth endpoint overrides still take precedence.
- Set `AGENTFLOW_TAPD_HOST` to a deployment-specific TAPD web host when needed. Generated TAPD work item links use `www.tapd.cn` by default.

## Container installation

For a single-machine evaluation, start with 2 vCPUs, 4 GiB RAM and 20 GiB of free disk for the platform, database and a small checkout. Start with 4 vCPUs and 8 GiB RAM if the same host will run Docker sandboxes and Chromium. These are planning estimates. Size production hosts based on simultaneous executions, checkout size and artifact retention, and attach more execution machines as needed. The Compose installer supports Linux x86_64 and arm64 and Docker Desktop on macOS.

```bash
./start.sh                        # install or start in the background (same as bash scripts/install.sh)
./start.sh logs                   # follow platform logs
./start.sh stop                   # stop; ./start.sh down removes containers but keeps data volumes
./start.sh restart                # restart the platform container (does not reload .env; use ./start.sh)
./start.sh pull                   # refresh images; times ghcr.io against ghcr.nju.edu.cn
MIRROR=ghcr.io ./start.sh         # install from ghcr.io without the speed test
MIRROR=ghcr.nju.edu.cn ./start.sh # force that host instead of the speed test
./start.sh dev                    # build this checkout instead (compose.dev.yaml)
./start.sh release                # switch a source build back to the published image
```

The installer checks Docker, Compose, Python 3 and curl. It offers to install missing Python/curl packages using apt, dnf or yum on Linux (Homebrew on macOS), Docker using its official installer, and the missing Linux x86_64/arm64 Compose plugin using the pinned official release with SHA-256 verification. A plugin is installed for the active Docker user, or system-wide when Docker requires sudo. macOS Compose comes from Docker Desktop. Set `LOOPFORGE_YES=1` to accept installation prompts; internet access and package-manager/administrator permissions are still required. The installer generates `.env` with unique secrets, pulls and starts the containers, then runs `scripts/install-schema-extensions.sh`: on PostgreSQL `migrations/postgres/001_baseline_extensions.sql` and `migrations/postgres/seed/*.sql`, on MySQL the observability columns, `migrations/seed/*.sql`, 031 and 034. It is safe to re-run. Set `AGENTFLOW_HTTP_PORT`, `LOOPFORGE_POSTGRES_PORT` or `LOOPFORGE_MYSQL_PORT` in the environment before the first run (or edit `.env` later) when the default ports are taken.

New installations save generated secrets, data paths and explicit overrides in `.env`. Compose supplies default ports, the bind address and the pinned image. Manage the external address and privileged execution settings in **Platform administration**.

Run it as the installation owner, including an ordinary Linux user. If that user cannot access Docker directly, the installer validates sudo and uses `sudo -n docker` consistently for Compose, schema installation and seeds. Before each operation it checks whether sudo credentials expired during a long build, prompting again in a terminal or failing with instructions in unattended mode. It does not require adding the user to the Docker group or logging out. For unattended installations run `sudo -v` first; `LOOPFORGE_YES=1` accepts installation prompts but does not bypass operating-system permissions. Without sudo or Docker access it fails immediately with instructions. Rootless Docker uses its active context's Unix socket; remote Docker contexts need a separately configured deployment because sandbox workspaces are local bind mounts.

`compose.yaml` is the published-image stack and never builds: `./start.sh`, `scripts/install.sh` and a plain `docker compose --profile platform up` all pull the GHCR release pinned there (currently `ghcr.io/goodloris/loopforge:0.12.0`). The pin matches the checkout's migrations and seeds, so check out a release tag when you install. Set `LOOPFORGE_IMAGE` (for example to an `@sha256:` digest) only to override it; a value saved in `.env` takes precedence over later pin changes.

To upgrade, update the checkout first, apply any manual migrations required by the release, then refresh the containers. The Compose upgrade applies sandbox migration 050 before starting the platform when needed. See [Migrating existing sandboxes to inline assets](#migrating-existing-sandboxes-to-inline-assets).

```bash
git fetch --tags && git checkout vX.Y.Z
./start.sh pull
```

The new `compose.yaml` brings the image pin and any new platform settings together, and `./start.sh pull` recreates the platform container when either changes. A source build from `./start.sh dev` is not rebuilt by `./start.sh pull`; run `./start.sh dev` again after updating the checkout. Running `./start.sh pull` alone keeps the pinned version. With `LOOPFORGE_IMAGE` saved in `.env`, change it to the checked-out release as well; a newer image with an older `compose.yaml` can miss settings that release needs.

The profile menu shows the installed version and build date when available. By default, a platform administrator visiting Studio triggers a background check of public release metadata of this fork (`goodloris/LoopForge`) on `api.github.com` for tagged builds. The request sends no credentials. Each instance caches successful checks for six hours and retries failed checks after fifteen minutes. Offline installations skip the check. Set `LOOPFORGE_RELEASE_CHECK=0` in `.env` to disable it. The update notice links to the release and upgrade instructions.

Where `ghcr.io` downloads stall, `./start.sh` and `./start.sh pull` time `ghcr.io` against [ghcr.nju.edu.cn](https://doc.nju.edu.cn/books/e1654/page/ghcr). Nanjing is used only when its manifest digest matches the digest just read from ghcr.io; that digest is what gets pulled, then tagged back to the name in `compose.yaml`, which trusts that host. A missing official digest, a mismatch, or a failed mirror pull stays on `ghcr.io`. `MIRROR=ghcr.io` forces the upstream registry; any other `MIRROR` host forces that registry, skips the speed test, and does not fall back. The choice is not written to `.env`. The pull policy stays `missing` on install, so a local image is kept and is not timed again; `./start.sh pull` times the registries and refreshes from the winner. The GitHub Release records the image digest; `docker image inspect --format '{{index .RepoDigests 0}}' ghcr.io/goodloris/loopforge:<pin>` should show the same digest after `@`. Docker's `registry-mirrors` setting, including `https://docker.nju.edu.cn`, only applies to Docker Hub and cannot be used as `MIRROR`. A `LOOPFORGE_IMAGE` value that is not a `ghcr.io` name:tag is left unchanged.

Online installs and upgrades also prefetch the enabled release browser sidecar before starting the platform. A tagged `ghcr.io` sidecar follows the same `MIRROR` policy and is tagged locally under its configured name. If a direct pull fails, the platform starts and retries the pull when the browser is first used. Set `AGENTFLOW_BROWSER_IMAGE` to use a different sidecar or `AGENTFLOW_BROWSER=off` to skip the browser.

```bash
./start.sh
MIRROR=ghcr.io ./start.sh pull
MIRROR=ghcr.nju.edu.cn ./start.sh pull
```

`./start.sh dev` (or `LOOPFORGE_BUILD_FROM_SOURCE=1 bash scripts/install.sh`) builds this checkout as `loopforge-platform:local` from `compose.dev.yaml`. It saves `COMPOSE_FILE=compose.yaml:compose.dev.yaml` in `.env`, so later runs and plain `docker compose` commands keep using the source build until `./start.sh release`. Source builds reuse npm, Go module and Go compiler caches.

Where the default Go proxy (`proxy.golang.org`) or npm registry is slow or blocked, add a mirror to `.env`; `compose.dev.yaml` passes it to the source build as `ARG GOPROXY` and `ARG NPM_CONFIG_REGISTRY`, and the defaults keep the public proxy/registry, so the published image is unaffected:

```bash
# in .env
GOPROXY=https://goproxy.cn,direct
NPM_CONFIG_REGISTRY=https://registry.npmmirror.com
```

`GOPROXY` covers `go mod download` and the Go builds; `NPM_CONFIG_REGISTRY` covers the chatbot bundle and the CLIs installed into the image at build time (it is not persisted into the image, so runtime CLI installs in sandboxes keep the default). The native build path (`bash scripts/dev.sh`) reads `GOPROXY` from `.env` through the same loader and feeds it to the host `go`. A plain `docker build` honours the same `--build-arg GOPROXY=… --build-arg NPM_CONFIG_REGISTRY=…`.

### Offline installation and private registries

Check out the same platform release on a connected machine and the target. Use Docker daemons of the same CPU architecture. On the connected machine, create a portable archive with the platform image, the database images in `compose.yaml` (PostgreSQL by default, MySQL when selected) and the release browser sidecar where available.

```bash
./start.sh export-images loopforge-images.tar
```

Transfer the archive and the release source checkout, including Compose, install scripts and migrations. On the target, provision Docker, Compose and Python 3 first. Then load the archive and start the platform.

```bash
./start.sh load-images loopforge-images.tar
LOOPFORGE_OFFLINE=1 ./start.sh
```

The target creates its own credentials and database. To upgrade, repeat the export and load for the desired release, update the target checkout and any image overrides, apply the release's required manual SQL migrations, and run `./start.sh pull`. Setting `LOOPFORGE_OFFLINE=1` is saved in `.env`. Both installation and upgrade verify the required images before starting the stack and skip registry pulls in this mode. Set it to `0` to resume online operation.

For a private registry, mirror the matching platform, database and browser images and set their tagged references in `.env` using `LOOPFORGE_IMAGE`, `LOOPFORGE_POSTGRES_IMAGE` (PostgreSQL installations) or `LOOPFORGE_MYSQL_IMAGE` (MySQL installations), and `AGENTFLOW_BROWSER_IMAGE`. Older platform releases without a published browser image need a separately built sidecar, or `AGENTFLOW_BROWSER=off`. Prepare images and packages for optional CLIs, custom Dockerfiles and stdio MCPs in advance. In private deployments, use models, repositories and MCP services that the selected execution machine can reach.

### Reusing checkout and image preparation

The Docker sandbox reuses images for identical Dockerfiles and build-context files. Host-side Git preparation for new runs uses a private repository cache where available. Each checkout authenticates to its remote and is independent of the cache after preparation. Repository settings can select a preferred sandbox for LOOPs configured to choose a sandbox automatically. All repositories in one run share that run’s sandbox.

Set `AGENTFLOW_WORKSPACE_IDLE_TIMEOUT` to a Go duration such as `4h` when eligible workspaces should stay available longer between runs. The default is `1h`. Keep this setting consistent across API and worker instances. Checkpoint restores still recreate dependencies excluded from the checkpoint archive.

Enable **Keep dependency download cache** on a platform-hosted Docker sandbox profile to let the same run reuse package downloads when its workspace is restored on the same host. The cache belongs to that workspace, sandbox profile and Docker image. npm, pnpm, Yarn Berry, pip and Go can use it through their cache settings. Yarn Berry uses the mount for its global cache or download mirror and honors the project's local cache settings, including committed zero-install cache files. Environment setup runs again when Docker recreates the sandbox and can reinstall dependencies from the cached downloads. Caches live beside the workspaces and final cleanup removes them. Abandoned caches become eligible for removal after seven days. Runner-hosted tasks, remote Docker daemons, privileged, read-only and offline sandboxes, and containers with a configured storage limit use normal package downloads.

### Access and release publishing

Pushing a `vX.Y.Z` tag on `main` runs the `release` workflow once the `platform` workflow has passed on that commit. The tagged `compose.yaml` must already pin `loopforge:X.Y.Z`. It publishes `ghcr.io/<owner>/loopforge` as `X.Y.Z`, `X.Y`, `latest` and `sha-<commit>`, smoke-tests the pushed digest with `./start.sh`, and creates the GitHub Release. Forks publish under their own owner; set the GHCR package visibility/access for your team before distributing the image. Images are pulled only when missing by default; use an immutable tag/digest, or set `LOOPFORGE_PULL_POLICY=always` when updating a mutable tag. Existing `.env` values take precedence; change the saved image or URL there when updating an installation. Compose waits for the API's health check with a bounded timeout before installing schema extensions and seeds.

On a password-only installation, open the platform and create the first account in the browser. If no administrator is configured, the login page offers this setup step and grants the account platform administration.

During initial setup, restrict the cloud security group or firewall to the operator's IP. Do not expose the first-account setup page to arbitrary Internet clients before the administrator account has been created.

The platform listens on `LOOPFORGE_BIND`, `0.0.0.0` by default, without prompting for an access URL. The installer prints the public, LAN and local addresses; on Tencent Cloud, Alibaba Cloud, AWS, GCP and Azure it reads the public IP from the provider's link-local metadata service, and elsewhere behind NAT you open the public IP yourself. `LOOPFORGE_PUBLIC_URL` is optional and only changes the printed address. Allow the HTTP port in the cloud security group/firewall, or use an HTTPS reverse proxy. Existing `.env` files are preserved; older installations without a bind setting now also listen on `0.0.0.0`. Local-only installations can set `LOOPFORGE_BIND=127.0.0.1`. Proxy WebSocket and streaming requests. Set `AGENTFLOW_SECURE_COOKIES=true` when HTTPS terminates at the proxy. Keep `AGENTFLOW_SESSION_SECRET` stable across API instances and restarts.

For team access over a LAN or VPN, use the installer’s LAN URL and set **Platform administration → External address** to the same address if bots and runners need to link back. For one operator on a server reachable by SSH, bind LoopForge to loopback and forward the port with `ssh -N -L 8090:127.0.0.1:8090 user@server`, then visit `http://127.0.0.1:8090` on the operator’s own machine. For Internet access, configure an HTTPS ingress for the deployment and use its address in platform settings.

The installer generates the required secrets and port defaults. Set project repositories and credentials, CLI models, the platform public address, and notification bots through their respective settings pages. Use `.env` for deployment-level infrastructure and optional compatibility overrides.

Enterprise authentication gateways can sign users in by header with `AGENTFLOW_TRUST_IDENTITY_HEADERS=true`. This option is off by default. The API then accepts `Staffname` / `x-staff-name` only from a loopback peer, and only when it can tell the request came from the gateway:

- Set `AGENTFLOW_IDENTITY_HEADER_SECRET` to a random value, and have the gateway send it in `X-AgentFlow-Gateway-Secret`. The gateway must overwrite, never pass through, the client's `Staffname`, `Staffid`, `x-staff-name` and `X-AgentFlow-Gateway-Secret` headers.
- Without a secret, any request carrying `X-Forwarded-For`, `Forwarded` or `X-Real-IP` is treated as a forwarded client, and its identity headers are ignored. This only protects proxies that add one of those headers: a same-host proxy that passes client headers through without adding them (for example nginx `proxy_pass` without `proxy_set_header X-Forwarded-For`), and any other process on the host, can still sign in as any user. Set the secret whenever header sign-in is on; the platform logs a warning at startup when it is missing.

Browser self-registration is available on password-only installations. SSO counts as configured only when both `AGENTFLOW_SSO_APP_TOKEN` and `AGENTFLOW_SSO_LOGIN_URL` are set. For gateway or SSO sign-in, provision administrators by setting `AGENTFLOW_PLATFORM_ADMINS` to their authenticated login names or by using the operator account command below. On a password installation that sets `AGENTFLOW_PLATFORM_ADMINS`, the browser offers no first-account setup and the listed login names cannot self-register; create those accounts with the operator account command.

The single-host Compose platform keeps a stable hostname so existing conversation and run workspaces remain reachable after container replacement. The installer and `./start.sh pull` retain the current container's hostname in `.env` when upgrading an older installation. For an upgrade managed directly with Docker Compose, record the current platform container's `docker inspect --format '{{.Config.Hostname}}'` value in `LOOPFORGE_WORKSPACE_HOSTNAME` before removing the container. Keep this value with the workspace volume.

### Project credentials

The installer and `./start.sh pull` configure `AGENTFLOW_PROJECT_CREDENTIAL_KEY` in `.env` when the setting is missing or blank. They preserve an existing nonempty setting. For a custom deployment, set it in the platform environment to a Base64-encoded 32-byte random key, which you can generate with `openssl rand -base64 32`. Share the same key across instances and keep it with database backups. After replacing the key, enter every value again on each existing credential to keep its bindings. Leaving values blank requires the previous ciphertext to be readable with the configured key.

Use a project-specific name for any credential that would otherwise share a variable name with a platform executor, Git authentication, or proxy setting. Runners receive only the variables selected for the current execution. Remote execution of these bindings requires Runner 0.12.1 or later (fork runners: 0.15.0 or later; 0.14.x fork runners lack it).

### Docker sandboxes

The platform exposes a built-in default sandbox (`generic-docker`, built from its own Dockerfile) even when the catalog SQL has not been installed. It is an in-memory fallback and does not insert database rows. An existing saved `generic-docker` profile takes priority, including its configured driver and environment. The default cannot be deleted; edit its configuration or create another profile to change how tasks run. LOOPs that do not choose a sandbox run in it. The full installer still imports starter LOOPs and the welcome project; the seeded `generic-docker` Dockerfile matches the platform image, so Compose sandboxes reuse `AGENTFLOW_ISOLATED_IMAGE` instead of building. Without the catalog SQL, the first run builds the built-in Dockerfile once.

`native` sandboxes use the execution machine's toolchains and the configured environment variables. For native LOOP checkouts, the host refreshes a private per-repository cache using the checkout's Git credentials and copies objects into each working tree. Docker sandboxes clone directly from the remote. The Compose platform image has no bwrap, so run native work on Runners or a natively installed platform. See [conversation workspaces](conversation-workspaces.md#仓库缓存). Migration `050_native_sandbox_inline_assets.sql` converts local profiles to native, preserves ordinary environment variables, and moves LOOPs relying on the old default to `generic-docker`.

For native services running as an ordinary host user, default/root Docker images run with that service user's UID/GID so private workspaces remain accessible without relaxing their permissions or adding capabilities. On macOS, LoopForge adds a read-only passwd entry when the image lacks an account for the mapped UID. Images that explicitly select a non-root user retain that identity. Operators must arrange compatible bind-mount ownership for those images.

The Compose deployment mounts the host Docker socket into the platform container so built-in AI LOOPs run out of the box. `AGENTFLOW_ISOLATED_IMAGE` points to the installed platform image: default sandboxes start separate sibling containers from that same image, with no second CLI download or image build. They do not mount the Docker socket. Custom Dockerfiles still build and cache their own images. The run workspace is mounted at `/workspace` on the Compose network. Because bind mounts are resolved by the host Docker daemon, `LOOPFORGE_DATA_DIR` (written to `.env` by `scripts/configure.sh`, default `./.data`) is mounted into the platform container at the same absolute path; workspaces and CLI state live under it. Native conversation workspaces bind-mount their conversation roots the same way, so `compose.yaml` sets `AGENTFLOW_CONVERSATION_DIR` to `${LOOPFORGE_DATA_DIR}/conversations`. Conversation workspaces in a Compose deployment use Docker sandboxes: the native (bwrap) sandbox needs user and PID namespaces, which the unprivileged platform container cannot create, and the image does not ship bubblewrap. Use a native installation or a connected execution machine for native sandboxes. Attachments and other per-user assistant state stay in `AGENTFLOW_ASSISTANT_SESSION_DIR` (`/data/assistant` in the `platform-data` volume), which is never mounted into a workspace. A platform container whose `AGENTFLOW_CONVERSATION_DIR` is unset keeps conversation roots there too, and opening a conversation workspace then fails with `mkdirat ... read-only file system`.

Docker LOOP nodes using a standard CLI executor first look for the CLI on the sandbox user's PATH. When it is missing, LoopForge uses a shared installation for the platform image where available or runs the same installer as conversation workspaces in the container. The install uses the sandbox's configured proxy, and later nodes in that container reuse the CLI. In-container installation requires a writable filesystem and access to the official package source. Read-only sandboxes can use a CLI from the image or the mounted toolchain. ZCode uses the official executable supplied by the image.

Access to the Docker socket is equivalent to root on the host. Two safeguards follow from that: there is no unisolated sandbox type, so every task the platform runs itself is in a sandbox (the `AGENTFLOW_LOCAL_SANDBOX` setting is gone), and only platform administrators can point a repository at a host source path. Even so, anyone who can run LOOPs can execute code in containers on this host, so only give accounts to people you trust and do not expose the service to untrusted networks. Agent CLIs also apply a bound repository's own configuration as their native rules define, including unattended LOOP runs: `AGENTS.md`/`CLAUDE.md` instructions, `.codebuddy/`, `.claude/settings.json` (hooks and environment) and `.mcp.json` can start commands or MCP servers inside the sandbox. Bind only repositories whose contents you trust. To run without the socket, remove the `docker.sock` volume from `compose.yaml`, then connect a separate Docker-capable worker or execution machine for LOOPs, including the welcome LOOP, which now runs in `generic-docker`.

#### Docker image cache compatibility

Platform cache tags are scoped to the workspace root and database. API and worker processes sharing the same Docker daemon and cache namespace must share the workspace filesystem and its file locks. Use separate Docker daemons for hosts with independent workspace filesystems.

During an upgrade, LoopForge can reuse an image under `agentflow-img-*` by adding a scoped tag. The legacy tag stays available to older Engines and Runners and keeps the image on disk even after the scoped tag is reclaimed. After upgrading all Engines and Runners that use the daemon and letting their old work finish, list the legacy tags on that daemon.

```bash
docker image ls --filter 'reference=agentflow-img-*:latest' --format '{{.Repository}}:{{.Tag}}'
```

For each tag to retire, set `image` to the full tag from the list. Run `docker ps -a --filter "ancestor=$image"`. After the check succeeds and shows no containers, run `docker image rm "$image"` to remove the tag. Docker keeps any layers still referenced by a scoped tag or another image.

### Privileged Docker sandboxes

Sandbox editors can request privileged mode for an individual Docker profile under **Advanced settings**. In **Settings → Execution machines**, administrators can change **Allow privileged Docker sandboxes** for platform Workers and cloud pool machines. Owners can change it for their own connected Runner. The setting defaults to off. The saved choice applies to subsequent starts immediately, including after an upgrade from a deployment that used a startup variable.

Enable this setting on machines whose users are trusted to run privileged workloads. Privileged containers can access host devices and may gain control of the Docker host. Privileged sandboxes on connected machines require Runner `0.13.2` or later. Automatic LOOP sandbox selection considers ordinary sandboxes, and a privileged profile can be selected explicitly. Privileged Docker sandboxes run in a private cgroup namespace (`--cgroupns=private`) and enable cgroup v2 controller delegation inside that namespace on startup without altering host cgroup settings. A non-root execution service continues to map default-root images to its UID and GID to keep workspace files accessible.

### Docker sandbox resource limits

Set CPU, memory, and storage limits under **Advanced settings** in a Docker
sandbox's configuration. Each new run or conversation workspace records those
settings in its sandbox snapshot. CPU and memory profile limits require Runner
0.12.6 or later. Storage quotas on a remote execution machine require a Runner
build that supports `storageMiB`.

Set machine-wide caps in the environment of each platform process or Runner
that starts Docker sandboxes. With the published Compose stack, set these
variables in `.env`. Restart the process to apply environment changes. Each
sandbox uses the lower configured value for a resource. An empty value or
`0` omits that setting. When both settings are omitted, Docker uses the
daemon's default.

| Setting | Limit |
|---|---|
| `AGENTFLOW_DOCKER_SANDBOX_CPU_MILLICORES` | CPU bandwidth. `1000` is one CPU. The minimum enabled value is `10`. |
| `AGENTFLOW_DOCKER_SANDBOX_MEMORY_MIB` | Memory in MiB. The minimum enabled value is `6`. Swap follows the Docker daemon's policy. |
| `AGENTFLOW_DOCKER_SANDBOX_STORAGE_MIB` | Container writable layer in MiB. The minimum enabled value is `1`. |
| `AGENTFLOW_DOCKER_SANDBOX_PIDS` | Total tasks, including threads. |

Docker applies CPU, memory, and PID limits to the whole workspace container,
including terminal sessions and later `docker exec` commands. The daemon must
support the requested controllers. When a container's configured limits change,
LoopForge replaces it the next time it opens the sandbox. The bind-mounted
checkout survives.

Storage quotas use [Docker's size option](https://docs.docker.com/reference/cli/docker/container/run/#storage-opt)
for the writable layer. The bind-mounted `/workspace` uses the host file
system's quota policy. With `overlay2`, the Docker data directory must be on XFS
mounted with `pquota`. LoopForge logs and skips the quota when the storage
driver or file system lacks quota support or when Docker uses the containerd
image store. Other creation errors are reported normally.

Image builds and browser sidecars run separately from the workspace container.

### Slow networks: clone and image build limits

Cloning a repository and building a custom sandbox image report progress while they work, and their errors keep the last lines of Git or Docker output. Conversations show the current Docker build step on the platform and on connected runners. A long, quiet Dockerfile step can continue until its caller or a configured limit stops the build. All settings take Go durations such as `90s` or `20m`. `0` turns a limit off. Set the variables on the platform process or execution machine that runs the command.

Runner conversation workspace preparation follows the conversation request's lifetime. Stopping the turn or losing the runner control connection cancels preparation.

| Setting | Default | Applies to |
|---|---|---|
| `AGENTFLOW_GIT_CLONE_STALL_TIMEOUT` | `5m` | `git clone` with no output. Not applied when the platform clones from a repository's local source path, whose final repack is silent. |
| `AGENTFLOW_GIT_CLONE_TIMEOUT` | off on the platform, `10m` on execution machines | Whole `git clone`. Execution machines keep their earlier fixed 10 minute limit as the default. |
| `AGENTFLOW_DOCKER_BUILD_STALL_TIMEOUT` | off | Optional no-output limit for `docker build`. A quiet `RUN` step counts as no output. |
| `AGENTFLOW_DOCKER_BUILD_TIMEOUT` | off | Whole `docker build`. |

A clone that is stopped this way is not retried, since a retry would wait on the same network. When the execution host reaches GitHub or Debian mirrors slowly, point git at a proxy (`git config --global http.proxy`) and use a nearby package mirror in the Dockerfile rather than raising these limits.

### Self-hosted Git repositories over HTTPS

In **Platform administration → Git Host Trust**, add an HTTPS host, including its port if it differs from 443. Resolve the hostname or enter approved IP addresses manually, then review and confirm the list. For an IPv4 server, enter its hostname in the host field and include its IPv4 addresses in the authorization. For a direct IPv6 connection, enter `fd00::2` for port 443 or `[fd00::2]:8443` for a custom port. The authorization covers that IP, and the Git server's TLS certificate must include the IP in its subject alternative names. A clone URL uses the bracketed form, for example `https://[fd00::2]:8443/team/repo.git`.

Signed-in users see the instance's hostname or IPv6 address and Git provider in **Personal settings → Git access tokens**. They can select the instance and enter their own token. The approved IP address lists appear in platform administration. When GitLab returns a merge request link with a different host or port, LoopForge tracks the MR using the authorized endpoint that it queried.

The platform checks the approved addresses before dialing for token verification, pull or merge request discovery, and status synchronization. HTTPS connections use the platform's normal TLS trust chain. For each registered hostname and port, the platform dials only the addresses in that authorization. `AGENTFLOW_GIT_EGRESS_ALLOW_CIDRS` applies only to hosts without an HTTPS authorization.

When migrating a host from deployment CIDRs, include every IP the platform should be able to reach in the authorization. To rotate an address, edit the saved list and review the added and removed addresses before confirming.

Once a host is authorized as **GitLab**, a repository on it can be added as a first-class GitLab repository: in **Project settings → Code repositories** or **Quick access**, paste its HTTPS link (sub-groups, `/-/` sub pages, `.git` and `git@`/`ssh://` forms are accepted; a link on any other host is rejected so a token is never sent elsewhere). It is stored with the merge-request project key `gitlab:<host>/<path>`, so LOOP delivery opens the merge request (the Agent uses `glab` with the per-host token), the merge-request gate confirms it, the scheduled integration step merges the work branch into the integrate baseline, and delivery status is polled — the same chain GitHub uses. Clone and push use the user's per-host Git access token over HTTPS. A repository on a host that is not authorized as GitLab is still added as a generic HTTPS Git transport (clone/push only). The administrator's host authorization is what marks a host as GitLab, so no deployment-wide GitLab URL is needed. GitLab Issue import is not part of this.

### Git repositories over HTTP

In **Platform administration → Git Host Trust**, enter an HTTP instance address and select **Authorize**. This accepts hostnames and literal IP addresses, such as `http://git.example.org:8080`, `http://10.0.0.5:8080` or `http://[fd00::2]:8080`. HTTP sends credentials in cleartext.

Under **Personal settings → Git access tokens**, select the authorized HTTP instance and enter your token and the server's Git authentication username if required. Add the repository using its `http://` clone URL. For a host that also has a managed provider, paste the `git clone http://host/team/repo.git` command to explicitly choose HTTP. **Check repository access** runs `git ls-remote` against a repository at that exact endpoint. A successful check confirms read access. A push also requires a server that accepts pushes and credentials with write access.

HTTP and HTTPS have separate authorizations and personal credentials. Git resolves hostnames using the execution environment. Platform-managed Git disables redirects for authorized HTTP credentials. HTTP repositories on an execution machine require Runner 0.12.4 or later (fork runners: 0.15.0 or later; 0.14.x fork runners lack it). The Git transport supports generic repositories. PR and MR APIs depend on the hosting provider.

If a Docker image lacks Git, the LOOP can install it and use the same host-scoped credential helper in that script. The installed Git uses its own HTTP redirect settings.

### Git repositories over SSH

Use Git SSH for GitLab.com, self-managed GitLab, Gitea, Gogs, GitHub, and other Git hosts that offer this transport. In **Project settings → Code repositories** or **Quick access**, enter the clone address, such as `git@gitlab.com:group/repo.git` or `ssh://git@git.example.org:2222/group/repo.git`, and select the existing default branch. GitHub HTTPS continues to use GitHub authorization or a PAT.

1. GitHub (`github.com:22` and `ssh.github.com:443`) uses built-in host keys. For another host, a platform administrator opens **Platform administration → Git Host Trust**, enters the hostname and optional port, and selects **Read key and review fingerprint**. The platform reads the public key through an SSH handshake subject to `AGENTFLOW_GIT_EGRESS_ALLOW_CIDRS`. For a private host, select an online personal Runner with access to the server and support for host-key discovery. You can also enter OpenSSH public keys manually, including multiple keys for a host. Check the displayed SHA256 fingerprints against the Git provider or server administrator before confirming. The registration applies across the platform to that exact host and port. Edits and removals are picked up by the next platform-managed Git operation or newly started workspace CLI or terminal session.
2. Runner **0.11.1** and later receive the matching platform entries when a task or workspace request needs Git SSH. Deployments can also point `AGENTFLOW_GIT_SSH_KNOWN_HOSTS` at a dedicated OpenSSH `known_hosts` file. For Compose, put the file under the `LOOPFORGE_DATA_DIR` bind mount and set its absolute path in `.env`. Entries in the platform file and administration page are combined. Use exact hostnames or IP addresses in the file, with `[host]:port` for a nondefault port. Platform-supplied trusted keys take precedence for the same host and port. Runner-local keys apply when the platform supplies only revocations or has no entries for that endpoint. Both sources apply explicit `@revoked` entries. The encoded entries have a 1 MiB allowance per dispatch. Runners **0.9.3** through **0.11.0** still need their own file and variable. A separate worker can read the registry from the shared database or use its own deployment file.

   If the database registry is unavailable, the platform logs the error and continues using the deployment file and built-in GitHub keys. Runner-local keys remain available under the same precedence rules. An unreadable configured `known_hosts` file still blocks Git SSH operations because it can carry revocations. The administration list marks invalid entries for removal, and an entry with a valid hostname can be repaired in place. Invalid entries contribute no trusted keys.

   Install Git and the OpenSSH client on execution machines and in custom sandbox images. A macOS Runner forwards signing requests over the Docker exec connection to a temporary socket inside the container. The private key stays in Runner memory. Use the Linux Runner helper from the same build as the macOS Runner. The normal Runner installation syncs the helper from the platform. Source builds can point `AGENTFLOW_RUNNER_BINARY` at the matching Linux helper using the `{os}` and `{arch}` placeholders. On Linux, Docker sandbox commands use a shared socket when the Runner and Docker daemon share the same kernel.
3. Generate dedicated SSH keys with no passphrase for unattended execution. Add each public key to your hosting account and grant access to the repositories it needs. Grant write access if the run must push. Under **Personal settings → Git SSH keys**, add one private key per SSH host, such as `gitlab.com` or `git.example.org:2222`. An omitted port means 22. Edit that host's entry to replace its key.

Repositories automatically use the current user's key for their SSH host and port; repositories on the same host and port share that key. The repository form only shows a red warning when that host has no personal key. This reminder does not block saving the repository or completing setup; credentials and host trust can be configured before the first Git operation. There is no repository-specific or default fallback key. Checkout and LOOP execution use the responsible user's keys. Conversation submission and the workspace terminal use the requesting user's keys. The temporary signing agent closes when the command or terminal ends. A terminal's agent never lives in the shared workspace: with the `bwrap` driver it sits in a private directory bound only into that terminal, and with the `local` driver (no isolation) it stays outside the workspace in a 0700 directory. Docker and seatbelt workspaces share one filesystem view among all their processes, so their terminals get no personal SSH key; push from there with the platform's submit action. `git@github.com:` and `ssh://git@github.com/` addresses are saved as GitHub repositories (HTTPS + token, automatic pull requests) unless `provider` is explicitly `ssh`. To rotate a key, replace it in settings and revoke the old public key at the host.

SSH handles clone, fetch and push. A conversation delivery returns the branch and commit SHA. You can optionally add a repository web URL to open the host and create a PR/MR manually. Issue import and PR/MR automation need a hosting API credential. To automate those actions, add a hosting-specific MCP in **Settings → Assets → MCP**, give it its own scoped token, and attach it to the relevant agent or workflow. [CNB does not support Git SSH](https://docs.cnb.cool/en/guide/git-access.html); it uses HTTPS with a CNB access token, which is outside this integration.

## Chat Bots (WeCom, Feishu, DingTalk)

Chat Bots are configured per project on the Bot page. The deployment provides:

| Variable | Default | Meaning |
| --- | --- | --- |
| `AGENTFLOW_CREDENTIAL_KEYS` | generated by `scripts/configure.sh` | `kid:base64(32 bytes)[,…]`; the first key seals new Bot secrets. Every replica needs the same value. Back it up with the database: without it saved secrets cannot be decrypted. |
| `AGENTFLOW_PUBLIC_URL` | `LOOPFORGE_PUBLIC_URL` | Address chat users open for account binding, run pages and WeCom write confirmation. Must be reachable from their browsers. |
| `AGENTFLOW_BOT_WORKERS_ENABLED` | `true` | `false` during an upgrade window: no receiving connections, no notification delivery, Bot configuration writes return `503 bot_maintenance`. |
| `AGENTFLOW_BOT_BODY_RETENTION_DAYS` | `90` | Days after a finished conversation turn, notification or write draft until its text and the native CLI log of the turn are removed. `0` keeps them. |
| `AGENTFLOW_BOT_RECORD_RETENTION_DAYS` | `180` | Days until the finished records themselves are deleted. `0` keeps them; a value below the body retention is raised to it. |

The retention cleanup runs hourly in each process that runs the Bot workers and never touches records still waiting for someone (in progress, ready to send or delivery unknown). Native CLI logs of Bot turns live in the CLI home under `AGENTFLOW_ASSISTANT_SESSION_DIR`; with several API replicas that directory must be shared, otherwise a replica that did not run a turn records its log as missing. Channel setup, upgrade and rollback steps are in the [enterprise IM manual](im-channels.md) (Chinese).

## Accounts

On a password-only installation, the first browser account becomes the platform administrator when there is no existing password account or configured administrator. Regular users can sign up while `AGENTFLOW_ALLOW_SIGNUP` is `true` (the default). Registered users can create requirements and run LOOPs on your workers, so set `AGENTFLOW_ALLOW_SIGNUP=false` for any installation reachable from untrusted networks and provision accounts explicitly.

`AGENTFLOW_ALLOW_PASSWORD_SIGNUP` closes only the password sign-up form and can never reopen what `AGENTFLOW_ALLOW_SIGNUP` closes. Unset or empty inherits `AGENTFLOW_ALLOW_SIGNUP`; `false`/`0`/`no`/`off` hides the login page's 注册 entry and makes `POST /api/auth/register` answer 403, while Feishu auto-provisioning still follows `AGENTFLOW_ALLOW_SIGNUP` and the Feishu tenant allowlist:

| `AGENTFLOW_ALLOW_SIGNUP` | `AGENTFLOW_ALLOW_PASSWORD_SIGNUP` | Password sign-up | New Feishu member |
|---|---|---|---|
| `true` (default) | unset | open | provisioned (tenant allowlist applies) |
| `true` | `false` | closed | provisioned (tenant allowlist applies) |
| `false` | any | closed | refused |

Existing accounts keep signing in with their password, and administrators keep creating accounts below, whatever these switches say. `/api/auth/setup` and `/api/platform/accounts` report `signupEnabled` (any self-service path open) and `passwordSignupEnabled` (the password form open).

"First account" means the deployment has no user at all, counted across every sign-in method (password, Feishu, GitHub, gateway, local login, API token owner). Only then does the login page ask for the administrator and the first registration become the administrator, even with sign-up closed. If someone signed in another way before the administrator was created, create the administrator with `loopforge-account -admin` instead.

Platform administrators create accounts under **Platform administration → Member accounts** (平台管理 → 成员账号): enter a login name and an initial password, optionally grant administration, and hand the password to the teammate. The same page lists every account and resets the password of a password account; accounts that sign in through GitHub or a gateway cannot be given a password there. New accounts join the welcome project, like self sign-ups.

When someone leaves, **Disable** (停用) their account on the same page. A disabled account cannot sign in by any method, and its existing browser sessions and API tokens stop working immediately. Nothing is deleted: **Enable** (启用) restores access, with the same password for a password account. Administrators cannot disable their own account or the last administrator who can still sign in. Without a browser, run `loopforge-account -user alice -disable` (or `-enable`); it reads no password. Apply `migrations/064_user_disabled.sql` on external MySQL (or `migrations/postgres/064_user_disabled.sql` on PostgreSQL), or let startup add the two columns.

LoopForge assumes a trusted team. Every signed-in account can list all projects, requirements and runs. Project settings and repositories can be changed only by the project owner or a platform administrator, and personal credentials only by their owner. Do not use one installation to separate untrusted tenants.

Without a browser, export the `.env` values for a native installation and run the explicit account command:

```bash
set -a; source .env; set +a
read -r -s -p 'Password: ' account_password; echo
printf '%s\n' "$account_password" | go run ./cmd/loopforge-account -user alice
unset account_password
```

Use `-admin` only when granting platform administration. Running the command again rotates that account's password. `-disable` and `-enable` change only whether an existing account can sign in. Password hashes use bcrypt. Browser sessions use signed HttpOnly, SameSite cookies and expire after seven days. No named person receives an implicit administrator role; additional administrators can be managed through the existing platform administration UI.

## Feishu (飞书) login

LoopForge can offer "飞书登录" on the login page next to password sign-in, for the China edition at `open.feishu.cn`. Password accounts keep working unchanged; a Feishu member who signs in for the first time is auto-provisioned a new account, recognised on later sign-ins only by their Feishu identity. An account that already connected the same Feishu identity in 个人配置 → 飞书 (any grant status, including disconnected) but does not sign in with it is not duplicated: the sign-in stops at a page (409) naming that account and asking the member to sign in to it and bind 「同时用于登录」 first. Nothing is bound automatically, because a connection is not consent to use Feishu as that account's sign-in. This also holds after the member disconnects Feishu: a revoked or expired grant still blocks auto-provisioning (the association is remembered), which is intended. The normal way forward is to sign in to that account and tick 「同时用于登录」 in 个人配置 → 飞书; if the member genuinely needs a separate new account on this Feishu identity instead, a platform administrator deletes the original account first (or handles it for them). There is no endpoint that clears a grant on its own.

Create a **custom app** (自建应用) in the [Feishu Open Platform](https://open.feishu.cn/app), and under **安全设置 → 重定向 URL** add the callback `https://<your-host>/api/auth/feishu/callback`. The app needs only the login capability (网页应用/「获取用户身份」); no contact (通讯录) scope is required, because LoopForge reads only `open_id`, `union_id`, `name`, `avatar_url` and `tenant_key` from `authen/v1/user_info` and never calls the directory API. Copy the app's **App ID** and **App Secret**.

Set these in `.env` (parsed literally by `scripts/load-env.sh`, so do not rely on shell expansion or `~`); `compose.yaml` forwards them to the platform container:

```bash
# in .env
LOOPFORGE_FEISHU_APP_ID=cli_xxxxxxxxxxxxxxxx
LOOPFORGE_FEISHU_APP_SECRET=xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx
# Comma-separated tenant_key allowlist. REQUIRED to admit anyone: an empty or
# unset list denies every Feishu sign-in (see below).
LOOPFORGE_FEISHU_ALLOWED_TENANTS=tenantkeyaaaaaaa
# Optional. When unset, the callback URL is derived from the request's scheme
# and host as https://<host>/api/auth/feishu/callback. Set it explicitly when
# the public URL differs from what the platform sees (e.g. behind a proxy that
# does not forward X-Forwarded-Proto), and make it match the URL registered in
# the Feishu console.
LOOPFORGE_FEISHU_REDIRECT_URI=https://<your-host>/api/auth/feishu/callback
```

The button appears only when both `LOOPFORGE_FEISHU_APP_ID` and `LOOPFORGE_FEISHU_APP_SECRET` are set. Feishu validates the redirect URI against the app's registered list, so a derived value cannot redirect the browser off-site.

Behaviour:

- **Tenant allowlist, deny by default.** `LOOPFORGE_FEISHU_ALLOWED_TENANTS` is a comma-separated list of `tenant_key`s. An empty or unset list rejects every sign-in, because auto-provisioning without a tenant limit would let any Feishu user register. A denied member sees their `tenant_key` on the error page and it is logged (`[feishu] sign-in denied: tenant_key ...`), so an administrator can add it to the allowlist.
- **Identity binding.** A member is matched only by (`union_id`, `tenant_key`), falling back to (`open_id`, `tenant_key`) when the app has no union id. A Feishu sign-in never matches an existing account by login name, Chinese name or email, so it cannot take over a password account such as `admin`. Auto-provisioned accounts get a generated login name (`feishu-…`), the member's Chinese name and their Feishu avatar. The binding is a row in `user_identities` (`provider=feishu`, `tenant`=tenant_key, `subject`=union_id or open_id); other sign-in providers will use the same table. Existing installs apply `migrations/039_user_identities.sql` (MySQL) or `migrations/postgres/039_user_identities.sql` (PostgreSQL) by hand; startup AutoMigrate also creates it.
- **Self-service signup.** Provisioning obeys `AGENTFLOW_ALLOW_SIGNUP`: when it is `false`, only already-bound Feishu members can sign in and new members are refused. `AGENTFLOW_ALLOW_PASSWORD_SIGNUP=false` closes only password sign-up and does not affect Feishu provisioning, so a Feishu deployment can keep auto-provisioning allowlisted members while the login page offers no 注册 entry (see [Accounts](#accounts)). The very first account on a fresh install (no user at all) becomes the administrator, the same rule password registration uses. New non-admin accounts join the welcome project.
- **State and sessions.** `/api/auth/feishu/start` draws a random 32-byte state, remembers it server-side for 10 minutes and also sets it in an HttpOnly `SameSite=Lax` cookie; `/api/auth/feishu/callback` requires the query state and the cookie to match and consumes the state once, so a missing, mismatched, expired or replayed state is rejected. A successful sign-in issues the same signed session cookie as password login. (The legacy enterprise-SSO `/api/auth/exchange` does not check an OAuth state; that is unchanged and out of scope here.)

### Verifying with a real Feishu app

Credentials are needed to test end to end. Once you have them:

1. In the Feishu console, add `https://<your-host>/api/auth/feishu/callback` under 安全设置 → 重定向 URL and enable the login capability; publish/enable the app for your tenant.
2. Put `LOOPFORGE_FEISHU_APP_ID`, `LOOPFORGE_FEISHU_APP_SECRET` and your `LOOPFORGE_FEISHU_ALLOWED_TENANTS` (your real `tenant_key`) in `.env`, then `./start.sh` to recreate the container (`./start.sh restart` does not read `.env` again).
3. Open the login page: the 飞书登录 button should appear. Click it, approve in Feishu, and confirm you land signed in. A first login auto-creates the account; signing out and back in reuses it.
4. To find your `tenant_key`, attempt a sign-in once with an empty allowlist and read it from the error page or the platform log, then add it to `LOOPFORGE_FEISHU_ALLOWED_TENANTS` and restart.
5. Check that password login and existing accounts are unaffected, and that a member from a tenant not on the allowlist is refused.

### Connecting Feishu for agents (personal settings → 飞书)

The same app lets each member connect their own Feishu identity in **个人配置 → 飞书**, so agents in conversation workspaces can call `lark-cli` (the lark-* skills) as the member who sent the round. The card appears only when `LOOPFORGE_FEISHU_APP_ID` and `LOOPFORGE_FEISHU_APP_SECRET` are set; there is no new environment variable.

- **Redirect URL.** Connecting reuses `/api/auth/feishu/callback` (the callback tells sign-in and connection apart by the one-time state), so nothing new is registered.
- **Permissions to enable in the Feishu console.** Under 权限管理, enable these **user-identity** (用户身份) scopes and publish a version. Feishu refuses the whole authorization page with error 20027 if any requested scope is not enabled.
  - Always: `offline_access` (without it Feishu returns no refresh token and the connection is refused).
  - 只读 (default): `docx:document:readonly wiki:wiki:readonly drive:drive:readonly sheets:spreadsheet:readonly calendar:calendar:readonly im:chat:readonly im:message:readonly search:docs:read search:message contact:user.base:readonly`.
  - 读写 (also): `docx:document wiki:wiki drive:drive sheets:spreadsheet calendar:calendar im:message im:message.send_as_user`.
- **Flow.** `GET /api/users/me/feishu/connect?preset=readonly|readwrite` sends the signed-in member to Feishu with PKCE (S256), the chosen scopes plus `offline_access`, and a one-time state bound to that member. The callback requires the same member to be signed in, exchanges the code on the OAuth 2.0 v3 token endpoint (`accounts.feishu.cn/oauth/v3/token`), reads the identity from `authen/v1/user_info`, applies the tenant allowlist, and stores the grant. The granted scopes shown in settings are the ones Feishu returned.
- **Identity rules.** A connection alone is not a sign-in: a password account may connect, and the Feishu identity is kept on the grant only (see the next item to also sign in with it). An account that signs in with Feishu may only connect that same identity (「请用登录本平台的飞书账号授权」), and an identity another account signs in with is refused.
- **Signing in with the connected identity (同时用于登录).** A signed-in member can make the Feishu identity they prove a sign-in of their existing account: tick 「同时用于登录」 when connecting (`/connect?…&login=1`, one authorization), or use 「同时用于登录」 on a connected account (`GET /api/users/me/feishu/bind`, a login-only authorization with PKCE and no API scopes). The callback adds a `user_identities` row (`provider=feishu`, `tenant`=tenant_key, `subject`=union_id or open_id, the same rule as Feishu sign-in) after the same checks: same signed-in member, tenant allowlist, and for a login-only binding the identity must match the connected grant. An identity that already signs in to another account (for example one Feishu sign-in auto-provisioned earlier) is refused with that account's login name; accounts are never merged automatically, so the page asks the member to sign in to that account with Feishu or ask an administrator. Administrators can remove an account's Feishu sign-in under 平台管理 → 成员账号 (「解绑飞书登录」, `DELETE /api/platform/accounts/{id}/feishu-login`); like self-service unbinding it is refused (409) when Feishu is the account's only sign-in, and it keeps the grant. An account that already signs in with a different Feishu identity must unbind it first. `DELETE /api/users/me/feishu/bind` unbinds, but only when the account keeps a local password or an identity of another provider; an account whose only way in is Feishu gets 409. Unbinding leaves the agents' grant as it is. No migration: `user_identities` already exists (039).
- **Storage and refresh.** Grants live in `user_feishu_grants` (one row per account, `UsersRepo`). Feishu's refresh token works once, so a refresh runs under a row lock and writes the new pair back in the same transaction; concurrent rounds on any instance wait and reuse the refreshed token. A refresh Feishu rejects for good (expired, revoked, already used, user or app no longer valid) marks the grant 已过期 and the member authorizes again; a network or Feishu server error keeps the grant. Tokens are stored in plaintext like the other personal credentials (column encryption is tracked in #47) and `GET /api/users/me/feishu` never returns them.
- **Disconnect.** `DELETE /api/users/me/feishu` deletes the tokens at once and then revokes the refresh token at Feishu (`oauth/v1/revoke`) on a best-effort basis.
- **Migration.** Startup AutoMigrate creates the table; existing installs can apply `migrations/043_user_feishu_grants.sql` (MySQL) or `migrations/postgres/043_user_feishu_grants.sql` (PostgreSQL) by hand. Both are idempotent.
- **Using the identity.** Conversation workspace turns and LOOP Agent nodes get lark-cli's `LARKSUITE_CLI_*` variables (bot identity always; the speaker's or responsible user's user token when connected); see `docs/conversation-workspaces.md#飞书身份lark-cli`. The platform image bundles `@larksuite/cli@1.0.100` (with `LARKSUITE_CLI_NO_UPDATE_NOTIFIER=1` and `LARKSUITE_CLI_NO_SKILLS_NOTIFIER=1` set in the image), so the default Docker sandbox, which reuses the platform image, has `lark-cli` out of the box. A custom sandbox image or a native installation needs it installed (`npm install -g @larksuite/cli@1.0.100`); do not put the app secret in a sandbox's environment or run `lark-cli config init` in the image. Execution machines need Runner 0.14.0 or later; runners built before the version renumbering that report 0.11.3 or 0.11.4 also qualify.
- **Read-write risk.** In 请求批准 mode, shell commands in a conversation workspace run without asking, and `lark-cli` is a shell command; with the 读写 level an agent can send messages or edit documents as the member without a per-command confirmation. That is why 只读 is the default.

## Default executor

`AGENTFLOW_DEFAULT_EXECUTOR` names the CLI that AI chat uses when nothing else names one. Leave it unset to keep CodeBuddy, the historical default.

- **Valid values:** `codebuddy`, `codex`, `claude-code` (`claude` is accepted too), `opencode`, `cursor`, `agy`, `kimi`, `pi`, `dsh`, `zcode`, `kiro`. Case and surrounding spaces are ignored. Any other value falls back to `codebuddy`, and the server logs one warning naming the bad value.
- **What it changes:** `/api/assistant/models` reports it as `defaultExecutor`. A browser with no saved CLI choice and no earlier conversation of its own starts new conversations on this CLI, as long as the user has it configured; otherwise the first configured CLI is used, as before. The AI orchestration panel and new AI scheduled tasks start on this CLI's first listed model. Chat API requests that name neither an executor nor a model run on this CLI's default model (`<cli>:default`), and a missing credential is reported for that CLI.
- **What it does not change:** existing conversations, a browser's saved CLI choice, saved scheduled tasks and LOOP definitions. Approval review, AI notification digests, Bot replies, requirement clarification and run evaluation keep their current models.
- **CLI not available:** if the default CLI cannot run for a user (for example `kiro` without `kiro-cli login` on the platform or one of their execution machines), the chat request is refused with a message that names that CLI and how to configure it; it is not rewritten to CodeBuddy.

With Compose, set it in `.env`; `compose.yaml` passes it to the platform container.

## Kiro CLI

Kiro CLI runs on a subscription login (`kiro-cli login`), never on an API key.

- **Execution machine without a sandbox (local driver):** Kiro uses the machine's own login and may refresh its token in its data directory.
- **Any sandbox (Docker, seatbelt, bwrap) and conversation workspaces:** each invocation gets a copy of only the login (no conversations or history) in its private HOME, so no sandboxed agent can read or write the machine's kiro-cli data. The copy refreshes its own access token; the refresh token does not rotate, so the machine stays logged in. Process sandboxes share one read-only copy of the machine's kiro-cli runtime, unpacked once under `AGENTFLOW_RUNTIME_CLI_DIR` (or the user cache directory).
- **Conversation workspaces:** before each start, the conversation's `KIRO_HOME` is cleared of everything except sessions, logs, login state and what the platform rewrites, so hooks or permission rules a workspace turn planted there do not load in a later turn.
- **Compose platform:** set `LOOPFORGE_KIRO_DATA_DIR` in `.env` to the absolute path of the host's kiro-cli data directory, for example `LOOPFORGE_KIRO_DATA_DIR=/home/<you>/.local/share/kiro-cli` on Linux or `LOOPFORGE_KIRO_DATA_DIR="/Users/<you>/Library/Application Support/kiro-cli"` on macOS (quote a path with spaces). Do not write `~`: the installer scripts read `.env` literally, and Compose resolves `~` against the home of the user running it, which is not yours when Docker is reached through sudo. It is mounted read-only at `/kiro-host`; without it Kiro CLI shows as unconfigured, and a chat that picks Kiro CLI is refused with a Kiro-specific message instead of falling back to CodeBuddy. Changing `.env` requires recreating the container (`docker compose up -d`); `./start.sh restart` does not pick up new values. The platform logs a warning at startup when the data directory has no `data.sqlite3`.

The image bundles kiro-cli 3.4.0 with its runtime in `KIRO_RUNTIME_DIR=/opt/kiro-runtime`. A custom sandbox image without kiro-cli installs the same pinned release on first use and unpacks the runtime (about 415 MB) into the private HOME.

## Workers and runners

The upstream process roles remain `-role api`, `-role worker` and `-role all`. API and worker instances must share the database and configuration appropriate to their deployment. Set `AGENTFLOW_CONTROL_TOKEN`, `AGENTFLOW_CONTROL_URL` and `AGENTFLOW_WORKER_URL` when separating control and execution. Set `AGENTFLOW_PLATFORM_MCP_URL` to the actual platform URL reachable from execution containers.

Personal runners are connected from the execution-machine page with a short-lived binding code. The installer is served at `/runners/install.sh`. `AGENTFLOW_RUNNER_BINARY` can point to binaries with `{os}` and `{arch}` substitutions. Container images bundle Linux/macOS amd64/arm64 runner and gate binaries. Native source installations can build on demand with Go.

A runner that registers again keeps its machine id only when it presents the session token it already holds (in `X-Runner-Session`; the session may have expired up to 7 days earlier) and its registration credential resolves to the machine's current owner. The shared bootstrap token resolves to no owner, so it can keep only machines it registered. Any other registration gets a new machine id and leaves the existing machine, its owner and its session unchanged. If two registrations present the same session at once, only the first keeps the id. Runner 0.14.1 and later send the session, as do runners built before the version renumbering that report 0.11.4; the platform checks the session proof, not the version. An older runner gets a new id the first time it re-registers and works under that id. Its old entry stays offline until it is removed with `DELETE /api/runners/{id}`: the owner can remove it from the execution-machine page, and a platform administrator can remove any offline machine, including shared ones registered with the bootstrap token. Default-machine selections must be set again.

In **Execution machines → Connect a new machine**, enter an absolute workspace root to include `--workspace` in the connection command. The installer saves the initial root in the service arguments. A manually started Runner accepts `--workspace` or `AGENTFLOW_RUNNER_WORKSPACE`. The default is `~/.agentflow-runner/workspace` for the user running the service.

With Runner 0.13.3 or later (fork runners: 0.16.0 or later; 0.14.x/0.15.x fork runners lack it), open **Workspace root** on a connected personal machine's card to change the default for new LOOP and conversation workspaces. The Runner checks that it can write there and saves the setting locally. The saved setting takes effect when the next workspace is allocated and survives restarts. Existing workspaces keep their assigned paths for execution, editing, and snapshot restoration. Both Native and Docker workspaces use these settings. The Native workspace IDE shows the execution machine and lets its owner copy the host path while the workspace is available.

LOOP deliverables support up to 20 MiB per file. Runner 0.13.0 or later (fork runners: 0.15.0 or later; 0.14.x fork runners lack it) transfers
declared files separately from the task completion report, so several files
can be handed off together. Installations with automatic Runner updates
enabled receive the bundled version after the platform release. Older Runners
keep their 1 MiB inline upload limit until they update.

The machine owner can select a compatible personal machine for a personal conversation or for a project conversation where they have write access. They can grant other users access through **Settings → Execution machines → Shared projects** for projects where they have write access. Members with write access can select a compatible machine shared with the project. **Use in this project** sets a default for that user and project. Each new turn on another member's machine requires a current grant and project write access for both the machine owner and the sender. Removing a grant clears the saved project defaults that pointed to the machine.

Docker workspaces on macOS use a Linux Runner executable for Git credentials and MCP calls. The installer chooses the architecture of the installed macOS Runner, including Intel binaries running under Rosetta. For a universal Runner on Apple Silicon it installs the arm64 helpers and adds the amd64 helpers when available. Foreground starts and the command printed by `--no-start` select the native arm64 slice, including from a Rosetta shell. On Intel Macs the installer installs the amd64 helpers. By default, it places the helpers next to the host binary. A Runner-side `AGENTFLOW_RUNNER_BINARY` template with `{os}` selects the installation and runtime path. To install both helpers, use `{arch}` and give each architecture a distinct destination. The installer saves the template for upgrades and includes it in launchd and in the startup command printed by `--no-start`. Helper paths must resolve to files separate from the macOS Runner.

The installer checks the helper destinations against the staged macOS binary and installs the required Gate MCP helpers before replacing an installed Runner. When the existing Runner has a working Docker helper, an upgrade requires a compatible helper at the new Runner's configured path before replacing the binary and restarting the service. Relative templates in the installed launchd configuration use the job's working directory. The installer and updater validate the Linux executable's format, architecture, and load segments before replacing it. Custom installs keep a compatible existing helper. A Runner built from a local checkout can build its companion from that checkout. A download URL with an `{os}` placeholder can supply both binaries when used as the Runner's download source.

When platform updates are enabled, macOS runners synchronize the helper in the background at startup. A failed version check is retried during rescans, including when an older helper remains usable. A readable, compatible local ELF or a locally configured script wrapper can be copied into a Docker workspace with executable permissions while the sync runs. Operations that need a missing helper for Git or MCP can wait up to five seconds for the initial sync. The background download continues within its own transfer timeout.

A runner 0.14.2 or later can host compose preview environments (`preview_deploy` / `preview_teardown`; design in `docs/proposals/compose-preview-environments.md`). On a dedicated Linux host with Docker Engine and the Compose plugin, tick **作为预览主机** on the runners page and run the copied command (set `AGENTFLOW_PUBLIC_URL` on the platform to the address other machines use; otherwise the command uses the address the page was opened with, and the page warns when that is a loopback address), which ends with `--preview-host`. The installer checks Docker, creates `/srv/lfpreview` and adds `-preview-host` to the service. The runner then binds its forward_auth verify listener on the docker bridge gateway (`docker network inspect bridge`, usually `172.17.0.1`) port 9001, writes the edge Caddy from `deploy/preview-edge/` (embedded in the binary) to `<root>/edge` and runs it as compose project `lf-preview-edge` on port 8088, and reports host IP, edge port and edge state in its heartbeat. It exits with the reason when the gateway cannot be read or the edge stack does not start. Until a platform administrator clicks **设为预览主机** on its card the verify listener answers 503; afterwards the runner fetches the shared secret over its own session within one heartbeat, and **轮换密钥** is applied the same way without a restart. `LOOPFORGE_PREVIEW_ROOT` (default `/srv/lfpreview`), `LOOPFORGE_PREVIEW_EDGE_PORT` (8088), `LOOPFORGE_PREVIEW_AUTH_ADDR`, `LOOPFORGE_PREVIEW_AUTH_UPSTREAM` (default `host.docker.internal:9001`), `LOOPFORGE_PREVIEW_CADDY` (`lf-caddy`) and `LOOPFORGE_PREVIEW_SECRET` (an explicit secret is never fetched or rotated, and such a runner cannot be chosen on the page) still override the defaults. Without `--preview-host` the runner keeps the manual setup: with `LOOPFORGE_PREVIEW_AUTH_ADDR` set, a secret shorter than 32 bytes or an address it cannot bind makes it exit. See `deploy/preview-edge/README.md` for both setups and the security boundary.

A platform administrator can share one CodeBuddy API Key under **Platform administration → Shared CodeBuddy Key** (平台共享 CodeBuddy Key): pick the network environment that issued it and the models members may use (the first is the default). Members without a key of their own then chat and run LOOPs on it, limited to those models; a role configured with another model runs on the default and the run says so. Members with their own key keep using it with any model. Clarification, reports, bots and run evaluation use the personal credentials of the relevant account. Scheduled prompts follow the selected CLI's credential and sponsorship settings. The key is stored in the database like personal keys and is never shown again after saving. `AGENTFLOW_ASSISTANT_SPONSOR_LOGIN`, which lent one account's key limited to `deepseek-v4.1-flash`, still applies while no shared key is configured.

Configure provider credentials in the platform UI, not the host's global CLI configuration. Credentials are bound to the responsible actor by the upstream runtime. The home composer and LOOP roles each choose a built-in CLI independently. Select the executor beside the home model selector; its API key (and optional Codex/Claude base URL) comes from your personal settings. Changing the executor preserves the draft; saved conversations record the executor used. Main Bot writes still pass through the platform tool gateway and its approval checks. Requirement clarification, Bot replies, notification reports and run evals run on the platform server on the CLI picked for them (Kiro CLI with the server's `kiro-cli` login, other CLIs with the responsible user's key). A scheduled assistant task can select any supported CLI and runs as an ordinary chat turn; Codex and Claude Code still need that account's own credential. Live model tests are opt-in; set `AGENTFLOW_LIVE_TESTS=1` only for the acceptance suites that need to load local credentials.

### Upgrading existing project conversations

After upgrading, the machine owner can resume a conversation already bound to their machine in a project where they have write access. To let other writable members continue that conversation on the same machine, the owner can grant access to the project under **Shared projects** (共享项目). Those members run with their own credentials or an applicable platform credential.

## Compose preview environments

A LOOP whose preview contract is `{"enabled": true, "kind": "compose"}` (optional `composeFile`, default `.loopforge/preview/compose.yaml`) gets a synthetic **部署预览环境** step: placed by hand from the designer palette (**预览环境**), or added automatically right before the first approval gate so reviewers can open it before accepting (after the last steps when the LOOP has no gate). It pushes each changed work branch, skips repositories whose pushed commit has no compose file, and deploys the rest as isolated `docker compose` projects on one dedicated preview runner. Run and requirement pages show each environment with its status, commit, URL and the `preview` account password; **打开预览** opens it through a one-time ticket. Environments are torn down automatically within about a minute once the requirement is done, cancelled or closed, or its delivery MRs are all merged or closed, and by hand from the card or `DELETE /api/preview-envs/{id}`. Design: [docs/proposals/compose-preview-environments.md](proposals/compose-preview-environments.md).

Place the deploy step at the join after every step that changes code: it commits and pushes the whole run workspace, so a step running beside it could have half-finished changes pushed (the LOOP designer warns about this). It cannot run inside a sub-LOOP, which shares its parent's workspace; put it in the parent LOOP. Runs on an execution machine need the shared workspace layout, as for pushing from a conversation. The preview runner must be online when the step starts, otherwise the step fails at once. The preview host clones each repository itself with the responsible user's Git credential, so it needs network access to the Git host.

The preview host is chosen on the runners page (above). Platform administrators can also manage it through `GET /api/preview-host`, `PUT`/`DELETE /api/runners/{id}/preview-host` and `POST /api/runners/{id}/preview-host/rotate-secret`; the secret is never returned. Choosing the host generates a 32-byte secret stored in `compose_preview_hosts`; the URL template defaults to `http://{id}.<dashed host IP>.sslip.io:<edge port>` from the runner's report and can be edited. Without a host the feature stays off and the deploy step says so.

Conversations publish previews too: the **预览** tab of the conversation side panel has **发布预览**, Main Bot calls the `preview_envs_deploy` tool when asked to publish a preview (and `preview_envs_list` to follow it), and the API is `POST`/`GET /api/assistant/sessions/{id}/preview-envs`. The scan, commit and push run under the conversation workspace lease (409 while another turn or a save holds it). Main Bot commits and pushes its work branch first; each project repository cloned in the conversation workspace is deployed from the branch its clone has checked out once that branch is pushed (from a pushed branch whose tip is a local branch head when the clone sits on the default branch or a detached HEAD; when several fit, the panel lists the candidates per repository and publishes the branch chosen for each; the API takes `branches` as `{repositoryId: branch}`, `branch` still applies to all) (a borrowed LOOP workspace is committed and pushed by the platform). The request returns at once with the environments deploying; the deploy finishes in the background. A conversation bound to a requirement shares the requirement's environment and URL with its LOOP runs; an unbound one gets its own (its creator may destroy it), torn down when the conversation is deleted or archived and 72 hours after its last deploy. Project writers and the conversation's creator may publish; tool results never carry the `preview` password, which project members read on the card.

Alternatively set all three on the platform (API and worker). When any of them is set they take precedence over the runners page, which then shows the host read-only:

| Variable | Value |
| --- | --- |
| `AGENTFLOW_COMPOSE_PREVIEW_RUNNER_ID` | ID of the registered runner on the preview host (runner version 0.14.2 or later) |
| `AGENTFLOW_COMPOSE_PREVIEW_BASE_URL` | URL template with `{id}`, for example `http://{id}.203-0-113-10.sslip.io:8088` (sslip needs the dashed IP form) |
| `AGENTFLOW_COMPOSE_PREVIEW_SECRET` | Shared HMAC secret of at least 32 bytes; the preview runner's `LOOPFORGE_PREVIEW_SECRET` must hold the same value |

The tables are created by startup AutoMigrate; `migrations/046_preview_environments.sql` and `migrations/047_compose_preview_host.sql` (MySQL) and their `migrations/postgres/` counterparts are the equivalent idempotent DDL. The admin password is stored in plain text and shown to project members: use these environments for sandbox data only.

## Observability schema

After the base tables have been created, run `bash scripts/install-schema-extensions.sh` for the Compose database. On PostgreSQL it applies `migrations/postgres/001_baseline_extensions.sql` (the same columns, `ADD COLUMN IF NOT EXISTS`), the `ON CONFLICT DO NOTHING` seed in `migrations/postgres/seed/`, and `migrations/postgres/038_generic_sop_host_credentials.sql`. On MySQL it installs absent `run_telemetry.adapter` and `run_logs.level` columns and their indexes from upstream migration `001_run_obs_generated_columns.sql`, then replays the `INSERT IGNORE` starter catalog and the built-in catalog rewrites from `031_generic_backend_openssh.sql`, `033_generic_sop_mr_node.sql`, `036_generic_backend_pip.sql`, `038_generic_sop_host_credentials.sql` and `057_loop_terminology.sql` in that order. The rewrites are repeatable and apply only to matching defaults. The installer runs it before printing the address, and `./start.sh pull` runs it again after recreating containers, so an older data volume upgraded to a newer image picks up the columns the new code reads and the built-in LOOP graphs the new code ships. It ends with `scripts/manual-migration-hints.sh`, which names the manual migrations the database still lacks. Application startup does not run data migrations.

For an external MySQL deployment, review that migration and check column existence before applying its corresponding statements. Stored generated columns can rebuild large existing tables; schedule the operation accordingly.

### Which migrations an upgrade needs

This section is about MySQL. PostgreSQL is supported for new installations only: its seed already holds what the MySQL data migrations add, and future changes come as numbered scripts in `migrations/postgres/` (see its README).

`migrations/` holds three kinds of script. Check the release notes for the files a given version adds, then read the script's own header before running it.

| Kind | Example | What an operator does |
| --- | --- | --- |
| Already applied by the installer and `./start.sh pull` | `001_run_obs_generated_columns.sql`, `migrations/seed/*.sql`, `031_generic_backend_openssh.sql`, `033_generic_sop_mr_node.sql`, `036_generic_backend_pip.sql`, `038_generic_sop_host_credentials.sql` (and the PostgreSQL baseline, seed and `038_generic_sop_host_credentials.sql`) | Nothing; the script above covers it |
| Applied before startup by `./start.sh pull` for an existing Compose database | `050_native_sandbox_inline_assets.sql` | See [Migrating existing sandboxes to inline assets](#migrating-existing-sandboxes-to-inline-assets) |
| Required upgrade migrations | `009_bot_interactions_utf8mb4.sql`, `036_git_http_credentials.sql` (MySQL and PostgreSQL) | Follow each migration's timing and prerequisites. [Migrating existing GitHub credentials](#migrating-existing-github-credentials) |
| Optional backfills and rewrites of existing rows | `016_public_optional_repositories.sql`, `021_assistant_session_sources.sql` | Run them if the installation needs the converted rows |

Compose runs `migrations/054_run_artifacts_content_mediumtext.sql` before the
platform starts, including during `./start.sh pull`. The native development
script runs the same migration against its Compose database. It widens an existing
`run_artifacts.content` column from `TEXT` to `MEDIUMTEXT` for inline artifacts
and preserves existing data, character set, collation and nullability. Larger
files use separate chunk tables added at platform startup.
For a deployment using an external MySQL server and no Compose startup, run this
SQL file in the deployment's database upgrade step before starting the new binary.
If the Compose migration fails, review `docker compose --profile platform logs
artifact-migration`, resolve the database error and rerun the upgrade.

### Migrating existing sandboxes to inline assets

For a published Compose release, check out the target release and run `./start.sh pull`. If other API or worker processes share the Compose database, stop them first. After pulling the images, the command checks that the target image supports inline Dockerfiles and that the database still has a legacy asset table. When both conditions hold, it stops the platform, saves a database dump in `.local/loopforge-before-050.*/loopforge.sql`, and runs 050 before starting the new platform. An empty database or one whose legacy tables are already gone skips 050.

If the backup or migration fails, the platform stays stopped. Fix the error and rerun `./start.sh pull`. Keep the original backup if you plan to roll back to a release that uses the old sandbox format, and restore it before starting that release.

To roll back to a release that uses the old sandbox format, check that release out, keep the platform stopped, recreate the database and load the dump (both are plain SQL; replace `<stamp>` with the backup directory):

```bash
./start.sh stop platform
# PostgreSQL
docker compose exec -T postgres psql -U loopforge -d postgres -c 'DROP DATABASE loopforge' -c 'CREATE DATABASE loopforge OWNER loopforge'
docker compose exec -T postgres psql -U loopforge -d loopforge -v ON_ERROR_STOP=1 < .local/loopforge-before-050.<stamp>/loopforge.sql
# MySQL
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u loopforge -e "DROP DATABASE loopforge; CREATE DATABASE loopforge CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci"'
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u loopforge loopforge' < .local/loopforge-before-050.<stamp>/loopforge.sql
```

Then start that release. The fork's `sandboxes_pre050`, `dockerfiles_pre050` and `environments_pre050` tables keep the original rows for inspection only; they are not a rollback path. Drop them once the upgrade is verified.

For a Compose source upgrade, stop the old platform and any other processes using the database, and back up the database while MySQL remains running. Run these commands before starting the new platform with `./start.sh dev`.

```bash
./start.sh stop platform
./start.sh migrate-sandboxes
```

For external MySQL deployments, stop the platform processes, back up the database and apply `migrations/050_native_sandbox_inline_assets.sql` directly before starting the upgraded platform.

The migration copies Dockerfiles into sandboxes, converts the stock `local` default to native (its LOOPs move to `generic-docker`) and, in this fork, every other local sandbox to a docker sandbox with the `generic-docker` Dockerfile (the Compose platform image has no bubblewrap for native; 0.9.0 ran local sandboxes in Docker). Switch such a sandbox to native on the sandbox page if it should run on an execution machine instead. Finish or cancel runs that froze a local sandbox before upgrading; they cannot be retried afterwards. The migration also drops the legacy Dockerfile and environment tables and includes the built-in Dockerfile fix from `031_generic_backend_openssh.sql`. Fresh installations seed the new sandbox format directly.

## Updating existing public LOOPs

These scripts are for MySQL installations; a PostgreSQL installation already has their result from its seed. Repository binding is optional for all built-in generic LOOPs. To update the original catalog instructions on an existing installation, explicitly apply:

```bash
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u loopforge loopforge' < migrations/016_public_optional_repositories.sql
```

This repeatable SQL changes only instruction fields that still match the original public seed. It preserves operator edits and project copies. New installations already receive these instructions from the public catalog seed; application startup does not migrate data.

On Compose installs, the installer and `./start.sh pull` add the 「发起 MR」 node to the built-in backend, frontend, and defect-fix LOOPs. They apply `033_generic_sop_mr_node.sql` to add the step, then `038_generic_sop_host_credentials.sql` to update the original MR role instructions. To apply the SQL manually, run both migrations in the same order.

```bash
cat migrations/033_generic_sop_mr_node.sql migrations/038_generic_sop_host_credentials.sql \
  | docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u loopforge loopforge'
```

Migration 033 checks that the node graph and 交付汇总 position still match the shipped template. It updates the 交付汇总 prompt only when it is unedited. Migration 038 replaces the original Git authentication instruction with guidance to use a hosting CLI, a configured MCP, or `git credential fill` for API access. Both migrations preserve project copies and can be repeated. The Git credentials of the run's responsible user need push access for the new step to complete.

To make the 测试验证 role of the same three LOOPs write 「未通过」 and fail the node when it cannot run the project's tests, apply `037_generic_test_role_requires_tests.sql` the same way:

```bash
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u loopforge loopforge' < migrations/037_generic_test_role_requires_tests.sql
```

The installer and `./start.sh pull` do not run it. It rewrites only unedited shipped prompts and is safe to repeat. They do run `036_generic_backend_pip.sql`, which adds `python3-pip` and `python3-venv` to the unedited built-in `generic-backend` Dockerfile to match the platform image.

To gate the tests of the same three LOOPs on an exit code and send a failed review or test back to 开发实现, apply `038_generic_sop_gates.sql` after 037. This one also exists for PostgreSQL, because installations seeded before it keep the old templates:

```bash
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u loopforge loopforge' < migrations/038_generic_sop_gates.sql
docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U loopforge -d loopforge < migrations/postgres/038_generic_sop_gates.sql
```

After it, 独立评审 and 测试验证 rework 开发实现 (at most 2 times in total: the limit counts the reworks of 开发实现) instead of failing the run, and 测试验证 runs `.loopforge/verify` from each repository's target branch once the role submits pass: a non-zero exit code sends the command output back to 开发实现. Commit that file to a repository to choose its test command, for example `python3 -m pytest -q`, and leave out tests that already fail on the target branch. Without it the test verdict stays the Agent's, which `test-report.md` states. The installer and `./start.sh pull` do not run 038; it rewrites only unedited shipped nodes, prompts and descriptions and is safe to repeat.

`scripts/install-schema-extensions.sh` (installer and `./start.sh pull`) and `scripts/dev.sh` end with a read-only check, `scripts/manual-migration-hints.sh`, that names 033, 037 or 038 with this command while a built-in template still lacks the `mr` node, still holds the pre-037 测试验证 prompt, or still has the shipped 独立评审 node without a rework target. On PostgreSQL it can only report 038.

The installer and `./start.sh pull` apply `057_loop_terminology.sql` to update the four built-in template names, their default MR guidance and the stock demo project description. On an existing non-Compose deployment, apply that SQL file directly to the LoopForge database after the catalog updates above. It is repeatable and preserves custom template names, project copies and run history.

### Test command gate

The built-in backend, frontend and bug-fix LOOPs gate 测试验证 on `.loopforge/verify`. Commit that file to the repository's target branch: the platform runs the committed version (edits made by the run do not count) from the repository directory, with the interpreter named on a `#!` first line or `sh` otherwise, and a non-zero exit code sends the output back to 开发实现. For example:

```sh
#!/bin/sh
python3 -m pytest -q
```

Leave out tests that already fail on the target branch. Without the file the test verdict stays the Agent's. The LOOP designer and a requirement's 执行进展 tab then show 「未配置验证命令（.loopforge/verify），测试结论由 Agent 判定」; GitHub repositories are checked on their main branch, and other repositories show that the platform cannot tell.

## GitHub credentials

Users can choose **Connect GitHub** in personal credentials or while adding a repository, copy the displayed PIN, and approve it on GitHub. The platform saves the grant to that signed-in user's existing Git credential slot. The repository picker lists repositories owned by the account, shared with it, or accessible through its organizations, supports pagination and search over loaded repositories, and copies the selected repository's real default branch into the form. PAT entry remains available.

New installations use the built-in LoopForge OAuth App. Users do not create applications, configure a Client ID, or request a PAT: choose **Connect GitHub**, copy the PIN and approve the LoopForge application on GitHub. GitHub's confirmation cannot be bypassed; device authorization is not a zero-interaction login.

Application configuration is a deployment concern and is not shown in personal credentials. Operators who need their own application can register an OAuth App, enable **Device Flow**, keep token expiration disabled until refresh support is available, and set its public Client ID with `AGENTFLOW_GITHUB_CLIENT_ID` in `.env`. No client secret is needed. The deployment environment overrides the built-in application and any database override. The administrator-only `PUT /api/auth/github/config` endpoint remains available for an explicit database override; an empty Client ID explicitly disables device authorization rather than silently restoring the default. Existing explicit configurations are preserved.

The flow requests the OAuth `repo` scope so private cloning, pushes, Issues and PR operations work. GitHub's OAuth scope covers accessible repositories; choosing a repository in LoopForge binds it to the project and does not narrow the OAuth grant. Organization SSO or third-party-app restrictions may require organization approval. See [GitHub's device authorization documentation](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/authorizing-oauth-apps#device-flow). Pending grants expire and are held only in API memory: use session affinity for `/api/auth/github/*` behind multiple API instances, and restart authorization after an API restart. Tokens and GitHub device codes are never sent to the browser.

GitHub Issue import and PR status synchronization use the project owner's Git token. Git operations and the optional GitHub MCP integration use the responsible user's token. Public reads may work without a token; private repositories and writes require repository access. GitHub MCP must be installed explicitly and sends credentials only to its official HTTPS endpoint.

Git commits created by the platform use the responsible local account name and a non-deliverable `@users.noreply.loopforge.invalid` email. A local account does not establish a corporate email or a verified GitHub identity.

### Migrating existing GitHub credentials

When upgrading to a version that reads HTTPS credentials by host (fork releases after 0.7.0, upstream v0.4.1), stop the old API and workers and keep the database running. Apply the target release's `036_git_http_credentials.sql` manually before starting the upgraded platform or running `./start.sh pull`; from then on a plain token in `user_configs.git_token` is no longer read. For Compose, use:

```bash
# MySQL
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_PASSWORD" mysql -u loopforge loopforge' < migrations/036_git_http_credentials.sql
# PostgreSQL
docker compose exec -T postgres psql -X -v ON_ERROR_STOP=1 -U loopforge -d loopforge < migrations/postgres/036_git_http_credentials.sql
```

The backfill copies existing GitHub personal access tokens and device-flow grants into `github.com` entries. If an installation already upgraded and a user's token is still in the legacy column, applying the backfill restores the missing entry. An existing `github.com` entry takes precedence. Both scripts can be repeated.

Verify the credentials after upgrading (every user with a plain token has a `github.com` entry in 个人配置 › Git HTTPS). After the rollback window, run `037_retire_plain_git_token.sql` (`migrations/` or `migrations/postgres/`) manually using the same command with the cleanup filename. It clears a legacy token only when the corresponding `github.com` entry holds the same value. If the values differ, both are kept. `scripts/manual-migration-hints.sh` names 036 while a plain token has no `github.com` entry and 037 while a verified copy remains.

## CodeBuddy authentication environment

In personal settings, choose the network environment belonging to the API key; the "get API key" link opens that edition's key page. A key from one edition returns HTTP 401 when sent to another edition, and keys from third-party model providers (DeepSeek, OpenAI and similar) are not CodeBuddy keys. The setting is per user; public installations do not assume an enterprise environment.

| Edition | Stored value | Key page |
| --- | --- | --- |
| International | empty | https://www.codebuddy.ai/profile/keys |
| China | `internal` | https://copilot.tencent.com/profile/ |
| iOA | `ioa` | https://tencent.sso.copilot.tencent.com/profile/keys |

`PUT /api/users/:id/credentials` accepts only these values (`public` and `China` are also understood) and rejects anything else with HTTP 400, because the CLI silently falls back to the international edition for values it does not recognize.

Other dedicated/self-hosted configurations are described in the [official CodeBuddy identity documentation](https://www.codebuddy.ai/docs/cli/iam). Configure the model catalog with `AGENTFLOW_ASSISTANT_MODEL` and `AGENTFLOW_ASSISTANT_MODELS`; ordinary roles can select a model independently.

## Isolated container acceptance

Asset evolution adds optional manual DDL and a separately applied product-template update. Follow the [asset evolution rollout instructions](api/evolution.md#l3-与部署): upgrade all execution instances and Runners together, start with project-private assets and repository-free document workflows, and keep L3 disabled initially. `AGENTFLOW_EVOLUTION_AUTO_ENABLED` defaults to false; a stored L3 policy does not override this deployment switch.

Run `python3 scripts/test-install.py -v` for installer regression tests covering sudo selection, direct Docker access, unattended permission failures, repeated installation, image mode and access URLs. With a locally built platform image, `LOOPFORGE_INSTALL_TEST_IMAGE=your-image bash scripts/test-install-live.sh` verifies real root and UID 65534 installations (PostgreSQL by default; `LOOPFORGE_INSTALL_TEST_DATABASE=mysql` for MySQL), non-loopback HTTP access, first-account creation and repeated installation in isolated Compose projects on random ports. This live test requires a Linux root test runner to drop privileges; it removes its own containers and volumes afterwards. To also exercise real sudo inside a disposable UID 1000 installer container, build `scripts/testdata/install-sudo.Dockerfile` with `--build-arg LOOPFORGE_TEST_BASE=your-image`, then pass that test image as `LOOPFORGE_INSTALL_SUDO_TEST_IMAGE`. The production installer itself does not require root.

From the repository root, run `bash scripts/test-container.sh` after installing `e2e/` dependencies and Chromium. It builds the production image, creates an isolated Compose project and database (PostgreSQL on 35437, or MySQL on 33317 with `LOOPFORGE_CONTAINER_DATABASE=mysql`) with the platform on 8093, provisions test accounts, explicitly applies the observability baseline and public catalog, checks bundled CLIs and cross-platform runner/gate binaries, and runs the public browser suite. Its containers and volumes are removed afterwards. Override `LOOPFORGE_CONTAINER_TEST_PORT`, `LOOPFORGE_CONTAINER_POSTGRES_PORT` and `LOOPFORGE_CONTAINER_MYSQL_PORT` when those ports are in use. Model calls are disabled for this clean-install check.
