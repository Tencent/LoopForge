# 假模型网关（测试夹具）

`server.mjs` 是一个零依赖（只用 Node 20+ 标准库）的小 HTTP 服务，模拟 OpenAI 兼容和 Anthropic 兼容网关的「列出模型」接口，供 e2e 用例把个人凭据的 Base URL 指向它，覆盖模型发现、Base URL 探测与失败回退，不需要真实模型或 Key。

## 平台实际发出的请求

依据 `internal/httpapi/assistant_engines.go` 的 `discoverAssistantEngineModels`（`GET /api/executor-models`、助手模型列表、`POST /api/users/:id/cli-models/probe` 共用）：

| 场景 | 请求 | 认证 |
| --- | --- | --- |
| OpenAI 风格（Codex、OpenAI 协议的 agent CLI） | `GET {Base URL}/models`；Base URL 一般以 `/v1` 结尾，即 `GET /v1/models` | `Authorization: Bearer <key>` |
| Anthropic 风格（Claude Code、Messages 协议的 agent CLI） | `GET {Base URL}/v1/models`，带 `anthropic-version: 2023-06-01` | 先 `Authorization: Bearer <key>`，401/403 时改用 `x-api-key: <key>` 重试 |

平台读取 `{"data":[{"id", "display_name" 或 "name", "reasoningEfforts" 或 "supported_reasoning_efforts"}]}`；401/403 视为 Key 被拒，其他非 200 视为错误；发现 4 秒超时、探测 10 秒超时。发现结果按（协议, Base URL, Key）缓存：成功 10 分钟、失败 1 分钟，所以每个场景请用不同的 Key 或网关端口。

## 网关支持的端点

| 端点 | 说明 |
| --- | --- |
| `GET /models`、`GET /v1/models` | 模型列表。带 `anthropic-version` 头时返回 Anthropic 形状（`type/id/display_name/created_at`、`has_more/first_id/last_id`），否则返回 OpenAI 形状（`object: "list"`、`id/object/created/owned_by/name`）。错误体也按对应风格返回 |
| `GET /_fake/health` | 网关自身健康检查 |
| `GET /_fake/requests` | 已收到的请求记录：`method/path/scheme/anthropicVersion/keyMatched/status`，不记录 Key 本身 |

其他路径一律 404。

## 配置

命令行入口读环境变量，命令行参数优先于环境变量。作为库调用 `startFakeGateway(options)` 时只认传入的选项，不读 `FAKE_GATEWAY_*`，用例不会被调用方的环境影响。

| 参数 | 环境变量 | 默认 | 作用 |
| --- | --- | --- | --- |
| `--host` | `FAKE_GATEWAY_HOST` | `127.0.0.1` | 监听地址。平台在 Docker Desktop 里时保持默认即可（`host.docker.internal` 会转发到宿主回环）；Linux Docker Engine 下用网桥网关地址（如 `172.17.0.1`）。不要用 `0.0.0.0`：网关接受任意 Key，`/_fake/requests` 也不鉴权 |
| `--port` | `FAKE_GATEWAY_PORT` | `0`（随机） | 监听端口 |
| `--models` | `FAKE_GATEWAY_MODELS` | `fake-model-a=Fake Model A,fake-model-b=Fake Model B` | 返回的模型，`id[=显示名]` 逗号分隔；空串返回空列表 |
| `--key` | `FAKE_GATEWAY_KEY` | 空（任意非空 Key 都接受） | 只接受这个 Key，其他 Key 返回 401 |
| `--auth` | `FAKE_GATEWAY_AUTH` | `any` | `bearer` 或 `x-api-key`：只接受该认证方式，另一种返回 401（`x-api-key` 可覆盖平台从 Bearer 回退的路径） |
| `--status` | `FAKE_GATEWAY_STATUS` | `200` | Key 校验通过后强制返回该状态码，例如 `403`、`500` |
| `--delay-ms` | `FAKE_GATEWAY_DELAY_MS` | `0` | 延迟响应，超过 4000 即触发平台发现超时 |

## 用法

```bash
# 命令行：启动后打印一行 "fake-gateway listening http://127.0.0.1:<port>"
node e2e/fake-gateway/server.mjs --models gpt-fake=GPT\ Fake --key test-key
FAKE_GATEWAY_STATUS=403 node e2e/fake-gateway/server.mjs --port 18900
```

```js
// 在用例里
import { startFakeGateway } from '../fake-gateway/server.mjs';
const gw = await startFakeGateway({ models: 'fake-codex-a', key: 'k1' });
// 个人凭据：codexBaseUrl = `${gw.url}/v1`，claudeCodeBaseUrl = gw.url
console.log(gw.requests); // 平台发来的请求
await gw.close();
```

状态对照（`GET /api/executor-models` 的 codex/claude 条目）：

| 场景 | origin/main | PR #72（c9c67bc5 实测） |
| --- | --- | --- |
| 无凭据 | 无 `source`，回退内置目录 | `source: "none"`、`availability: "none"`、`models: []` 并带 notice（名下 Runner 用本机账号登录时为 `source: "builtin"`、`unverified`） |
| 网关返回模型 / 已保存目录 | `source: "personal"`，只列这些模型 | 同左，另加 `availability: "verified"` |
| 有 Key 但网关 401/403/超时 | 无 `source`，回退内置目录 | `source: "builtin"`、`availability: "unverified"`，仍列内置目录 |

用法示例见 `e2e/api/72-executor-models.test.mjs`。

覆盖不到的分支：Base URL 恰好是 Anthropic 官方地址（`https://api.anthropic.com`）时，平台只发 `x-api-key`，不先试 Bearer。假网关的地址不可能是它，所以这条路径不在覆盖范围内。

## 自测

```bash
node --test e2e/fake-gateway/server.test.mjs
```

`.loopforge/e2e` 在跑 API 用例前会先执行这个自测。
