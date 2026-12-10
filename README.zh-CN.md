<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/hero-zh-dark.svg">
    <img src="docs/assets/readme/hero-zh.svg" alt="LoopForge —— 从想法，到合入的代码。在沙箱对话工作区里与编码 Agent 协作，用 LOOP 固化交付流程，关键节点由人把关。" width="100%">
  </picture>
</p>

<p align="center">
  <a href="https://github.com/Tencent/LoopForge/actions/workflows/platform.yml"><img src="https://img.shields.io/github/actions/workflow/status/Tencent/LoopForge/platform.yml?branch=main&label=CI&style=flat-square" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-7b61ff?style=flat-square" alt="MIT License"></a>
  <img src="https://img.shields.io/badge/自主部署-Docker-526ce8?style=flat-square&logo=docker&logoColor=white" alt="Docker 自主部署">
  <a href="https://github.com/Tencent/LoopForge/stargazers"><img src="https://img.shields.io/github/stars/Tencent/LoopForge?style=flat-square&color=f59e0b" alt="GitHub stars"></a>
</p>

<p align="center">
  <a href="https://trendshift.io/repositories/300138?utm_source=repository-badge&amp;utm_medium=badge&amp;utm_campaign=badge-repository-300138" target="_blank" rel="noopener noreferrer"><img src="https://trendshift.io/api/badge/repositories/300138" alt="Tencent%2FLoopForge | Trendshift" width="250" height="55"/></a>
</p>

<p align="center">
  <a href="README.md">English</a> · <b>简体中文</b>
</p>

<p align="center">
  <a href="#两种工作方式">两种工作方式</a> ·
  <a href="#快速开始">快速开始</a> ·
  <a href="#loop-如何运行">LOOP</a> ·
  <a href="#功能一览">功能</a> ·
  <a href="#loopforge-local">本地版（计划下线）</a> ·
  <a href="#常见问题">FAQ</a> ·
  <a href="#文档">文档</a>
</p>

https://github.com/user-attachments/assets/10b8ae2e-d7e7-4b78-8876-c45818d4a08f

<p align="center"><sub>80 秒产品演示（1080p，有声）。</sub></p>

**LoopForge** 是一个可自主部署的团队工作台，让你和编程 Agent 一起交付软件。在对话里把需求告诉 **Main Bot**：它会按需打开 Docker 沙箱、检出项目仓库、把任务分派给项目角色，最后提交 PR。某种做法被验证有效后，把它存成 **LOOP**（由 Agent、脚本和人工关口组成的可复用交付流程），下一个需求就按同样的方式交付，评审和验收都在流程里。

干活的是编程 Agent CLI：CodeBuddy、Codex、Claude Code、OpenCode、Cursor CLI、Antigravity、Kimi Code、Pi、DeepSeek Harness 和 ZCode；LoopForge 负责它们外面的角色、沙箱、检查点和留痕，全部运行在你自己的环境里，MIT 开源。

## 两种工作方式

| | **与 Main Bot 对话** | **运行 LOOP** |
| --- | --- | --- |
| 适合 | 探索、快速修复、与 Agent 反复迭代 | 阶段固定、需要签字确认的可重复交付 |
| 如何运行 | Main Bot 按需打开[对话工作区](docs/conversation-workspaces.md)（带项目仓库的 Docker 沙箱），并把项目角色作为子 Agent 调用 | 引擎按顺序执行 Agent、脚本、人工关口和子 LOOP 节点，每次运行有独立沙箱 |
| 你如何把控 | 回复中途排队或「引导」消息；在对话里暂停、恢复或接管正在运行的 LOOP | 在人工关口审批；打回到指定环节返工；从任意节点重试或重跑 |
| 交付物 | PR/MR，或直推合入共享分支（`mode=direct`） | 文档、代码或 PR，以及每个节点的产物和日志 |

两种方式都挂在同一套**需求**上：无论改动来自对话还是 LOOP，都能追溯到原始需求，并计入交付与成本统计。

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/chat-home-dark.svg">
    <img src="docs/assets/readme/chat-home.svg" alt="LoopForge 对话工作台：在输入框中描述需求，@ 面板列出角色、技能、需求和 LOOP" width="100%">
  </picture>
</p>

<p align="center"><sub>对话首页：描述需求，用 <code>@</code> 引用角色、技能、需求、LOOP 或仓库；每个会话可单独选择执行器、模型和确认模式。</sub></p>

## 为什么需要 LoopForge

让编程 Agent "修一下这个 Bug"，结果往往取决于这一次的运行：可能跳过方案，可能忘了跑测试，可能自己评审自己的代码，也可能做到一半停下而没人发现。做演示没问题，但团队交付不能这样。

- **可重复。** 同一条 LOOP、同样的阶段、同样的检查，每个需求都一样。内置后端、前端、缺陷修复、产品方案四类 LOOP 可直接起步。
- **角色分离。** 方案、实现、评审、测试各有独立的角色提示词、执行器、模型、规则、Skills 和 MCP 工具；同一个角色既能做 LOOP 节点，也能在对话中作为子 Agent 调用。
- **人在回路之上。** Agent 自主运行，你负责监督：随时暂停、引导或接管；需要人拍板的地方由人工关口拦下，看完报告再放行，或打回到指定环节返工。
- **可观测、可续跑。** 节点状态、工具轨迹、日志和产物集中呈现；支持暂停、重试失败步骤、从任意节点重跑。
- **技术栈和服务器都是你的。** 执行器支持 10 种编程 Agent CLI，从 CodeBuddy、Codex、Claude Code 到 OpenCode、Cursor CLI 等；工具接入 GitHub、Skills、MCP；运行环境可选 Docker 沙箱或你自己的机器。

## 快速开始

支持 **macOS 和 Linux**，Windows 的服务端部署暂不支持。先准备 **Git** 并克隆仓库。安装脚本会检查 Docker、Compose、Python 3 和 curl，并在获得确认后补装缺少的组件：Linux 的 Python/curl 支持 apt、dnf、yum，Compose 插件支持 x86_64/arm64 并校验官方发行文件的 SHA-256；macOS 需要可运行的 Python 3 和 Docker Desktop，可通过 Homebrew 补装缺少的组件。支持普通用户运行，需要时通过 Docker 组或 sudo 操作 Docker。设置 `LOOPFORGE_YES=1` 可接受安装提示；安装和拉取镜像需要可用的外网连接。

```bash
git clone https://github.com/Tencent/LoopForge.git
cd LoopForge
./start.sh
```

`./start.sh` 直接拉取 `compose.yaml` 中 pin 的 GHCR 发布镜像，不在本地构建（`bash scripts/install.sh` 效果相同）。安装流程会创建 MySQL 和平台服务，生成配置与会话密钥，并导入内置沙箱、通用 LOOP 和体验项目；无需在宿主机安装 Go 或 Node.js。模型 API Key 和 GitHub 授权在启动后由用户配置。用 `./start.sh logs`、`stop`、`restart`、`pull` 管理服务；需要从源码构建时用 `./start.sh dev`。

离线主机可使用 `./start.sh export-images loopforge-images.tar` 在联网机器导出同版本、同架构的镜像。把镜像包和发布源码传到目标机器，先运行 `./start.sh load-images loopforge-images.tar`，再运行 `LOOPFORGE_OFFLINE=1 ./start.sh`。安装会生成该主机自己的凭据。资源估算、升级和私有仓库配置见[部署指南](docs/deployment.md#offline-installation-and-private-registries)。

国内拉取 `ghcr.io` 经常中断。`./start.sh` 和 `./start.sh pull` 会并行探测 `ghcr.io` 与南京大学镜像 [ghcr.nju.edu.cn](https://doc.nju.edu.cn/books/e1654/page/ghcr)。只有先从 ghcr.io 拿到 manifest 摘要，且南京返回同一摘要时，才按这个摘要拉取并改回 `compose.yaml` 里的原名；这表示信任该主机，因为下载结果会被标成官方镜像名。拿不到官方摘要、摘要不一致，或镜像拉取失败时，仍走 `ghcr.io`。`MIRROR=ghcr.io` 固定走官方源，`MIRROR=ghcr.nju.edu.cn` 固定走南京，选择不会写入 `.env`。发布说明里有 digest，可用 `docker image inspect --format '{{index .RepoDigests 0}}' ghcr.io/tencent/loopforge:<pin>` 核对，`@` 后面的摘要应一致。`compose.yaml` 不用改。Docker 引擎里的 `registry-mirrors`（包括 `https://docker.nju.edu.cn`）只加速 Docker Hub，不能填在 `MIRROR` 里。

```bash
./start.sh
MIRROR=ghcr.io ./start.sh
MIRROR=ghcr.nju.edu.cn ./start.sh pull
```

在线安装和升级会在启动前预拉已启用的浏览器镜像。带 `ghcr.io` 标签的侧车也使用 `MIRROR`，拉取后在本地保留配置所用的镜像名。

打开安装脚本输出的地址创建账号，第一个账号自动成为管理员。服务默认监听 `0.0.0.0:8090`；在云主机上，安装脚本会从云厂商的元数据服务读取公网 IP 并直接打印出来，放通安全组端口即可访问，或配置 HTTPS 反向代理；管理员账号创建前，建议只允许你的 IP 访问。首页的「快速接入」会带你配置模型凭据、绑定仓库并选好默认 LOOP。

GitLab、Gitea、Gogs 等托管可[配置 Git SSH](docs/deployment.md#git-repositories-over-ssh)，用个人密钥检出和推送分支。Issue 与 PR/MR 自动化需要托管平台的 API Token 或另行配置的 MCP。[CNB 官方仅支持 HTTPS + 访问令牌](https://docs.cnb.cool/zh/guide/git-access.html)。

### 在云服务器上安装

1. **准备机器。** 一台 Linux 云服务器（推荐 Ubuntu 22.04 / 24.04，x86_64 或 arm64 都可以）。镜像和沙箱工作区比较占空间，磁盘建议预留 30 GB 以上。
2. **放通安全组。** 入站放通 22（SSH）和 8090。创建管理员账号之前，8090 只对你自己的 IP 开放。
3. **登录服务器。** 用 `ssh root@<公网IP>`（或云厂商默认的 `ubuntu` 用户）登录。很多云厂商默认禁止 root 用密码登录，密码正确也会提示 `Permission denied`，这时改用 SSH 密钥，或在控制台用网页终端登录。
4. **安装并启动：**

   ```bash
   sudo apt-get update && sudo apt-get install -y git curl python3
   git clone https://github.com/Tencent/LoopForge.git
   cd LoopForge
   ./start.sh
   ```

   没装 Docker 时脚本会询问并自动安装。完成后会打印 `http://<公网IP>:8090`。
5. **创建管理员。** 在浏览器打开该地址，注册的第一个账号就是管理员。之后再按团队需要放开 8090 的访问范围。只给内部成员使用时，可在 `.env` 中设置 `AGENTFLOW_ALLOW_SIGNUP=false` 关闭自助注册，再重新执行 `./start.sh` 生效。

<details>
<summary><b>绑定域名并开启 HTTPS</b>（推荐用于公网访问）</summary>

<br>

把域名的 A 记录解析到服务器公网 IP，安全组放通 80 和 443。以 Caddy 为例（Ubuntu 24.04 / Debian 12 可直接用 apt 安装），它会自动申请和续期证书：

```bash
sudo apt-get install -y caddy
sudo tee /etc/caddy/Caddyfile >/dev/null <<'EOF'
loopforge.example.com {
    reverse_proxy 127.0.0.1:8090
}
EOF
sudo systemctl reload caddy
```

然后在 `LoopForge/.env` 中加入 `AGENTFLOW_SECURE_COOKIES=true`，并重新执行 `./start.sh`。确认能通过 `https://` 访问后，可以在安全组中关闭 8090，只保留 80 和 443。

</details>

<details>
<summary><b>升级与备份</b></summary>

<br>

升级：先按下面的方法备份，再在 `LoopForge` 目录检出目标发布 tag 并刷新容器。发布版本的 `compose.yaml` 固定了配套的镜像、迁移脚本和种子数据，数据会保留：

```bash
git fetch --tags && git checkout vX.Y.Z   # 替换为目标发布版本
./start.sh pull
```

不要用 `git pull`：从发布 tag 检出（detached HEAD）时会直接报错；在 `main` 分支上则可能拉到未发布的提交，和固定的镜像版本对不上。如果 `.env` 里设置了 `LOOPFORGE_IMAGE`，也要改成同一版本。新版本如果附带 `migrations/` 下的数据迁移脚本，不会自动执行，请按部署指南的[升级需要哪些迁移](docs/deployment.md#which-migrations-an-upgrade-needs)审阅后手动导入，升级步骤详见[部署指南](docs/deployment.md#container-installation)（英文）。

备份数据库（建议升级前做一次，也可以放进 cron 定时执行）：

```bash
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysqldump -uroot --single-transaction --routines --triggers --databases loopforge' \
  | gzip > "loopforge-$(date +%F).sql.gz"
```

当前用户没有 Docker 权限时，在 `docker` 前加 `sudo`。

</details>

> **中国大陆云主机：** 部分机器从 GitHub 拉取仓库很慢，克隆超时会导致对话工作区打不开。目前可以先为 git 配置代理，见[慢网络说明](docs/deployment.md#slow-networks-clone-and-image-build-limits)（英文）。后续我们会提供 CNB、镜像仓库等加速方式。

### 免 API Key 体验

新注册的账号会自动加入 **LoopForge 体验项目**，其中有一条只包含脚本和人工审批的 LOOP：

1. 切换到体验项目，打开 **流程模板**，进入 **平台验收 · 脚本与审批**。
2. 点击 **运行流程**。真实脚本会生成一份报告，然后在审批节点等你确认。
3. 在 **待我确认** 或运行详情页审批通过，观察流程继续执行并产出最终产物。

### 真实任务需要准备什么

| 我想要… | 需要准备 |
| --- | --- |
| 跑通脚本 + 人工审批体验 | 什么都不需要 |
| 与 Main Bot 对话、生成文档或新项目 | 所选执行器的 API Key |
| 修改已有仓库（通过对话或 LOOP）并提交 PR | 模型凭据 + GitHub 仓库（在个人设置中连接 GitHub） |

<details>
<summary><b>更多配置说明</b>：执行器、GitHub、沙箱、访问模型</summary>

<br>

- **执行器。** 首页对话、需求澄清、Bot 回复、通知汇报、运行评测和静态预览均可选择 CLI 与模型。每个 LOOP 角色可以独立选择 CLI，内置交付模板跟随负责人的执行器。定时提示词使用任务所选的 CLI。将使用中的流程配置为其他 CLI 后，平台可在未安装 CodeBuddy、未配置其 Key 的环境中运行。[部署与升级说明](docs/deployment.md#choosing-an-executor)

  | 执行器 | 凭据 | 安装方式 |
  | --- | --- | --- |
  | **CodeBuddy** | 个人 Key，或管理员配置的平台共享 Key（覆盖对话和 LOOP 运行） | 默认内置，源码构建时可省略 |
  | **Codex** | 个人 Key；已连接的执行机器可使用本机登录 | Docker 镜像内置 |
  | **Claude Code** | 个人 Key；已连接的执行机器可使用本机登录 | 首次使用时从 npm 安装并缓存 |
  | **OpenCode · Kimi Code · Pi** | 仅个人 Key | 首次使用时从 npm 安装并缓存 |
  | **DeepSeek Harness** | 仅个人 Key | Docker 镜像内置 |
  | **Cursor CLI · Antigravity** | 仅个人 Key | 首次在对话中使用时通过厂商安装脚本安装；不会装进 LOOP 沙箱 |
  | **ZCode** | 仅个人 Key | 未内置，需安装到服务或执行机器的 PATH 中 |

  Claude Code 之后的 7 种 Agent CLI 每次运行都在私有 HOME 目录里生成模型和 MCP 配置，因此始终使用需求责任人在个人设置中填写的 Key 和 Base URL，即使在已连接的执行机器上也一样。团队推广时，每位成员需要各自配置凭据。首次安装需要能访问 npm 或对应厂商；[原生部署](docs/deployment.md#workers-and-runners)需安装所选执行器的 CLI。
- **企业微信通知。** 从本 Dockerfile 构建的平台镜像内置 `wecom-cli`，发布镜像将在下个版本包含它；原生部署需要另行安装，详见[部署指南](docs/deployment.md#native-development)。
- **GitHub 可选。** 所有内置通用 LOOP 都可以不绑定仓库运行：产品方案交付文档，前后端新项目在任务工作区交付源码；缺陷修复仍需提供待修代码和复现材料。需要修改已有代码或提交 PR 时再绑定仓库。
- **交付到仓库。** 在个人设置中点击「连接 GitHub」，用设备码授权后选择自己的仓库（已内置 LoopForge 授权应用，无需申请 PAT，仍可手动填写 PAT），再配置执行器凭据（或绑定本机执行机器），之后既可以运行一条项目 LOOP，也可以直接让 Main Bot 修改代码并提交 PR/MR。
- **沙箱。** 默认 Compose 安装中，LOOP 运行和对话工作区都使用 Docker 沙箱容器，由平台通过宿主机 Docker socket 启动；默认沙箱复用已安装的运行镜像，安装后无需再构建；自定义 Dockerfile 仍单独构建。Docker socket 赋予平台控制宿主机 Docker 的权限，因此只适用于可信团队，不构成不可信多租户隔离边界；详见[部署边界](docs/deployment.md#accounts)。重复执行安装脚本会保留已有数据。
- **账号与访问。** 新安装默认监听所有网卡（已有安装保留原配置），面向可信团队：已登录用户可以读取实例内各项目的数据，团队成员可在登录页自助注册（在 `.env` 中设置 `AGENTFLOW_ALLOW_SIGNUP=false` 可关闭）。对团队以外开放前，请先阅读[账号与访问边界](docs/deployment.md#accounts)。
- **远程访问、HTTPS、独立 Worker。** 见[部署指南](docs/deployment.md)。
- **参与 LoopForge 本身的开发？** 用 `bash scripts/dev.sh` 原生运行（需要 Go 1.26.11+）。

</details>

<a id="sop-如何运行"></a>

## LOOP 如何运行

**LOOP** 就是每次交付遵循的工作流程。Agent、脚本和人在同一次运行中衔接：

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/sop-flow-zh-dark.svg">
    <img src="docs/assets/readme/sop-flow-zh.svg" alt="LOOP 流程：需求 → 澄清需求、设计方案、开发实现、独立评审（Agent）→ 运行测试（脚本）→ 人工验收（人工关口）→ 交付；验收不通过可打回开发实现返工" width="100%">
  </picture>
</p>

<p align="center">
  <img src="docs/assets/readme/designer-zh.svg" alt="LoopForge 流程设计器中的内置缺陷修复 LOOP 项目副本，选中「独立评审」节点，右侧检查器显示角色、执行器与失败策略" width="100%">
</p>

<p align="center"><sub>流程设计器中的内置缺陷修复 LOOP。每个步骤选择一个角色；检查失败时可以打回到前面的步骤。</sub></p>

| 节点 | 作用 |
| --- | --- |
| **Agent** | 一个角色（提示词、执行器、模型、规则、Skills、MCP 工具），负责设计、实现、评审或测试。 |
| **脚本** | 确定性的 Shell 步骤：构建、测试、Lint、生成报告。不需要 AI 的地方就不用 AI。 |
| **人工关口** | 暂停运行，等人检查产物后放行，或打回到指定环节。 |
| **子 LOOP** | 把另一条 LOOP 作为子流程复用。 |
| **预览构建** | 构建静态站点并归档，供评审查看。 |

每个节点声明自己的产物和依赖，依赖完成后引擎自动推进下一步。从内置 LOOP 起步，按项目调整角色、规则和执行环境，随着流程演进发布新版本。

<p align="center">
  <img src="docs/assets/readme/run-approval-zh.svg" alt="LoopForge 运行详情：报告脚本已完成，流程停在人工关口，提供确认通过、补充信息重跑、退回上游三种操作" width="100%">
</p>

<p align="center"><sub>停在人工关口的运行：确认通过继续下游、补充信息重跑当前节点，或退回上游重做。</sub></p>

**我们实际跑过的一次交付：** 四个 CodeBuddy 角色依次完成 Python 修复的规划、实现、独立评审和交付汇总；三个真实测试通过，运行等待人工批准，批准后再次验证代码与验收时一致。这条链路已沉淀为[可复用验收用例](e2e/api/45-delivery-model.test.mjs)，覆盖范围和未联调项见[实测记录](docs/validation.md)。

## 功能一览

| 方向 | 能力 |
| --- | --- |
| **对话工作台** | Main Bot 支持按会话选择执行器、模型和确认模式；`@` 引用角色、技能、需求、LOOP 和仓库；回复进行中发送的消息进入排队托盘，「引导」可打断当前回复立即发送；生成的文件在侧边产物抽屉中预览、看源码和下载。 |
| **对话工作区** | 按需创建带项目仓库的 Docker 沙箱，把项目角色作为原生子 Agent 调用，并能直接控制正在运行的 LOOP 工作区：暂停、恢复或接管。 |
| **流程设计器** | 在画布上编排 Agent、脚本、人工关口、子 LOOP 和预览构建节点；支持失败打回、配置检查、版本历史与发布。内置后端、前端、缺陷修复和产品方案 LOOP。 |
| **角色** | 可复用的角色定义：提示词、执行器、模型、规则、Skills、MCP 工具、产物与门禁，LOOP 节点和对话子 Agent 共用。 |
| **需求到交付** | 无论通过 LOOP 还是直接在对话中交付，需求都全程跟踪；支持 PR/MR 状态跟踪、合入检测和共享分支直推。 |
| **运行与审批** | 实时节点状态、工具轨迹、Worker 日志、节点产物快照和工作区预览；所有等你处理的关口集中在 **待我确认**。 |
| **AI 定时任务** | 周期性 Agent 任务，具备完整的工作区、LOOP 与 MCP 权限；共享任务市场提供带版本和参数的任务模板；新需求可自动派发 LOOP。 |
| **统计与成本** | 研发效能指标、业务领域报表（可导出静态 HTML/SVG），以及按公开标准价核算的 LOOP 与对话 Token 成本。 |
| **执行环境** | 平台 Worker、Docker 沙箱，或连接一台使用你自己工具和仓库的本地执行机器。 |
| **团队协作** | 密码账号、项目与成员、浅色 / 深色 / 跟随系统主题，以及有 OpenAPI 描述的 HTTP 与 MCP API。管理页面支持中英文，对话工作台目前为中文界面。 |

<p align="center">
  <img src="docs/assets/readme/sops-zh.svg" alt="流程模板页的「内置」标签：通用后端交付、通用前端交付、通用产品方案和通用缺陷修复四条 LOOP" width="100%">
</p>

<p align="center"><sub>内置 LOOP 是平台维护的只读蓝图，复制到本项目后即可运行和修改。</sub></p>

## LoopForge Local

> **计划下线（仅限 Local 版）。** LoopForge Local（`loopforge-cli`）已计划下线，后续不再维护（不再新增功能或发布新版本）。自主部署的 **LoopForge 平台版** 不受影响，继续正常迭代。已发布的 `loopforge-cli` 版本仍可按固定版本供既有项目使用，安装固定版本、继续使用既有工作流并保留产物的说明见 [Local 使用指南](docs/local/usage.zh-CN.md)。

要在编码 Agent 中使用平台项目和 LOOP，请[通过 MCP 将 CodeBuddy 接入 LoopForge 实例](docs/local/usage.zh-CN.md#通过-mcp-连接-loopforge)。Local 仍可在编码 Agent 中独立运行内置工作流，无需启动 LoopForge 服务端。

| | 平台版 | Local（计划下线） |
| --- | --- | --- |
| 适合 | 团队共享对话工作区、LOOP、审批与运行记录 | 个人开发者在 IDE / CLI 中使用 |
| 依赖 | Docker + Python 3 | Node.js 20+、Python 3.8+ 和一个编程助手 |
| 工作流 | 与 Main Bot 对话 + 可视化画布自定义 LOOP | 内置 Classic / Portable 工作流 |
| 证据留存 | Web 工作台中共享运行详情、审批和指标 | `artifacts/{task_slug}/` 下的产物 + 可选本地看板 |

## 常见问题

**体验需要 API Key 吗？**
不需要。体验 LOOP 只包含脚本和人工审批。对话和 Agent 步骤需要所选执行器的 Key。平台不附带模型额度，凭据由你自己配置。

**必须接入 GitHub 吗？**
不必。对话、文档和新项目都在任务工作区完成。需要修改已有仓库或提交 PR 时再接入 GitHub。

**什么时候用对话，什么时候用 LOOP？**
探索和迭代用对话，Main Bot 同样可以提交 PR。当你希望每个需求都按同一套做法交付，有固定的评审、测试和签字环节，就把它做成 LOOP。Main Bot 可以启动、暂停和接管 LOOP 运行，两种方式可以配合使用。

**和 Dify、n8n、Flowise 有什么区别？**
它们是通用的 AI / 自动化工作流搭建平台。LoopForge 专注于 **用编程 Agent 做软件交付**：实现者与评审者等角色分工、带真实仓库的 Docker 沙箱、GitHub 交付、人工验收关口和运行证据。

**和直接用 Claude Code / Codex / CodeBuddy 等编程 CLI 有什么区别？**
LoopForge 不替代它们，而是编排它们。每个 Agent 步骤和每轮对话都运行这些 CLI 之一；LoopForge 补上外面的部分：谁来做、在哪个沙箱里、按什么顺序、经过哪些检查、由谁签字。

**可以直接暴露到公网吗？**
新安装默认监听所有网卡，面向可信团队。开放前请阅读[账号与访问边界](docs/deployment.md#accounts)并配置 HTTPS。安全漏洞请按[安全政策](SECURITY.zh-CN.md)私密报告。

## 文档

| 我想了解 | 从这里开始 |
| --- | --- |
| 部署、账号、执行机器与凭据 | [部署指南](docs/deployment.md) |
| 对话工作区、AI 定时任务与 Token 成本口径 | [对话工作区](docs/conversation-workspaces.md) · [AI 定时任务](docs/ai-scheduled-task-capabilities.md) · [Token 成本统计](docs/token-pricing.md) |
| 继续使用 Local 旧版工作流（计划下线） | [LoopForge Local](docs/local/usage.zh-CN.md) · [版本差异](docs/local/editions.md) |
| 扩展平台或接入 HTTP / MCP API | [架构](docs/architecture.md) · [API 参考](docs/api/README.md) · [共享定时任务 API](docs/api/shared-schedules.md) |
| 参与前端开发 | [前端设计约定](design.md) |
| 功能覆盖与发布就绪情况 | [实测记录](docs/validation.md) · [验收矩阵](docs/testing/acceptance-matrix.md) · [发布评审](docs/release-readiness.md) |
| 来源与长期维护方式 | [开源范围](docs/open-source-scope.md) · [上游同步策略](docs/upstream-sync.md) |

## 交流群

扫描二维码加入 LoopForge 交流群。

<img src="docs/community-wecom-qr.png" alt="LoopForge 交流群二维码" width="200" />

## 参与贡献

欢迎通过 Issue 和 PR 分享使用场景、报告问题，或改进流程、工具适配和平台体验。请先阅读[贡献指南](CONTRIBUTING.zh-CN.md)；安全问题请按[安全政策](SECURITY.zh-CN.md)私密报告。

如果 LoopForge 对你有帮助，欢迎点个 Star，让更多人看到它。

<a href="https://star-history.com/#Tencent/LoopForge&Date">
  <img src="https://api.star-history.com/svg?repos=Tencent/LoopForge&type=Date" alt="Star history" width="600">
</a>

## 许可证

[MIT](LICENSE)。第三方组件保留各自许可证与版权声明，见 [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md)。
