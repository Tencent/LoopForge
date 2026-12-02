# 客户工单看板（Tencent Knot 演示案例）

内部客服与主管使用的轻量工单看板：REST API + MySQL 8 + Vue 3 同源单页看板。

> **全部数据均为虚构演示数据**，不含任何真实客户信息、内部地址或凭据。

- 接口契约（冻结）：[`contract/interface-contract.md`](contract/interface-contract.md)
- 后端：Node.js 22 + Express 4 + mysql2（无 ORM，全部参数化查询）
- 数据库：MySQL 8，`utf8mb4`，DDL 幂等
- 前端：Vue 3 + Vite + TypeScript（运行时依赖只有 `vue`，无 UI 框架）

```
.
├── Dockerfile                 # 多阶段：前端构建 → API 运行时（同源托管 dist）
├── docker-compose.yml         # api + mysql:8.0（健康检查 + 一条命令启动）
├── contract/                  # 冻结的跨端接口契约
├── server/                    # REST API + DDL + 测试 + 脚本
│   ├── db/schema.sql          # utf8mb4 幂等 DDL
│   ├── src/                   # app / routes / repo / validate / errors / cors / static
│   ├── scripts/               # migrate / seed / loadtest
│   └── tests/                 # 纯函数单测 + 真实数据库接口测试
└── frontend/                  # Vue 3 + Vite + TS 看板
    └── src/{keys,types,api,components}
```

## 1. 一条命令启动（Docker）

```bash
cp .env.example .env          # 按需修改占位密码
docker compose up -d --build
curl -s http://127.0.0.1:8080/api/health     # {"status":"ok"}
open http://127.0.0.1:8080/                  # 同源打开看板
```

- `mysql` 服务使用 `mysql:8.0`，启动参数 `--character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci`。
- `api` 服务等待 `mysql` 健康检查通过后启动，启动时自动执行幂等 DDL（`AUTO_MIGRATE=true`）。
- 同源：`GET /` → 前端 `dist/index.html`，`GET /assets/*` → 静态资源，`GET /api/**` → API；`/api/**` 未定义路由返回 JSON 404（不会回退成 HTML）。

停止与清理：

```bash
docker compose down            # 保留数据卷
docker compose down -v         # 连数据卷一起删除
```

## 2. 本地开发（无 Docker）

以 root 或具备建库权限的账号准备 MySQL 8，并创建应用账号：

```sql
CREATE DATABASE IF NOT EXISTS knot_ticket CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
CREATE USER IF NOT EXISTS 'ticket'@'127.0.0.1' IDENTIFIED BY 'change_me';
GRANT ALL PRIVILEGES ON knot_ticket.* TO 'ticket'@'127.0.0.1';
```

后端：

```bash
cd server
npm ci
export DB_HOST=127.0.0.1 DB_PORT=3306 DB_USER=ticket DB_PASSWORD=change_me DB_NAME=knot_ticket
node scripts/migrate.js        # 幂等建表，可重复执行
node src/server.js             # 默认 8080，启动时也会再跑一次幂等 DDL
```

前端（开发服务器，`/api` 代理到 `127.0.0.1:8080`）：

```bash
cd frontend
npm ci
npm run dev                    # http://127.0.0.1:5173
```

前端生产构建（由后端同源托管，**默认走真实 API**）：

```bash
cd frontend && npm ci && npm run build     # 产物 dist/index.html，资源为相对路径
cd ../server && npm start        # STATIC_DIR 默认解析到 frontend/dist，同源打开看板
```

离线静态预览（显式模拟数据，用于没有可达后端时演示交互）：

```bash
cd frontend && VITE_USE_MOCK=true npx vite build --base=./ --outDir ../dist-demo --emptyOutDir
npx serve ../dist-demo           # 或任意静态服务器；页面顶部有「模拟数据演示」横幅
```

> 该预览不发起任何网络请求（mock 在浏览器内存中），仅用于页面演示；集成验收必须使用上面的
> 「后端同源托管 + 真实 MySQL」链路。

## 3. 环境变量

### 后端

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `PORT` | `8080` | API 与静态托管端口 |
| `DB_HOST` / `DB_PORT` | `127.0.0.1` / `3306` | 数据库地址 |
| `DB_SOCKET_PATH` | 未设置（走 TCP） | 可选，Unix socket 路径。设置后 API 与迁移脚本都经该 socket 连接（host/port 不再生效）；compose 默认设为 `/var/run/mysqld/mysqld.sock`，用于绕开「无 TLS 的 TCP 首次 `caching_sha2_password` 认证需 RSA 公钥」的限制，**不修改** MySQL 的密码认证方式 |
| `DB_USER` / `DB_PASSWORD` / `DB_NAME` | `ticket` / 空 / `knot_ticket` | 由部署注入，不写死在代码里 |
| `CORS_ALLOWED_ORIGINS` | `http://localhost:5173,http://127.0.0.1:5173` | 逗号分隔白名单，精确匹配回显 |
| `STATIC_DIR` | 内置解析为 `frontend/dist` | 前端产物目录；相对 `server/src/server.js` 解析，`npm start` 即可同源打开看板 |
| `AUTO_MIGRATE` | `true` | 启动时执行幂等 DDL |
| `DB_POOL_SIZE` | `10` | 连接池上限 |
| `DB_QUEUE_LIMIT` | `DB_POOL_SIZE × 5` | 排队上限（有限队列，满了立即 503，不再无界排队） |
| `DB_CONNECT_TIMEOUT_MS` | `3000` | 建连超时（≤5000） |
| `DB_ACQUIRE_TIMEOUT_MS` | `2000` | 取连接的截止时间；超时返回 503，迟到的连接立即归还 |
| `DB_QUERY_TIMEOUT_MS` | `5000` | 单条语句超时（同时设置会话 `max_execution_time`） |

### 前端（构建期）

| 变量 | 默认 | 说明 |
| --- | --- | --- |
| `VITE_API_BASE` | `/api` | API 前缀；前后端不同源时显式设为绝对地址 |
| `VITE_USE_MOCK` | 未设置（关闭） | 仅当字面量 `"true"` 时启用内置模拟数据，页面顶部显示醒目横幅「**模拟数据演示**：未连接后端，仅用于页面预览，不可作为验收证据。」；**mock 结果不得作为集成验收证据** |

## 4. 接口

所有业务接口以 `/api` 开头，线上枚举值一律使用中文（`待处理/处理中/已解决`、`低/中/高`）；前端内部键只在 `frontend/src/keys.ts` 转换。

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/health` | 探活，响应体恰为 `{"status":"ok"}`，不查库 |
| GET | `/api/tickets` | 列表，参数 `status` / `priority` / `page` / `pageSize`（全部可选，空值省略） |
| POST | `/api/tickets` | 创建，成功 `201` 返回完整对象（含 `id`、`createdAt`、`status:"待处理"`） |
| GET | `/api/tickets/{id}` | 详情；不存在 `404` |
| POST | `/api/tickets/{id}/transition` | 状态流转（前端唯一入口） |
| PATCH | `/api/tickets/{id}/status` | **兼容别名**，与上一行完全等价、同一 handler、同一记录 |
| OPTIONS | `/api/**` | CORS 预检，恒 `204` |

### 字段与校验

| 字段 | 规则 |
| --- | --- |
| `title` | 必填，1–80 码点（1 个 emoji 计 1），全空白视为空 |
| `description` | 必填，1–2000 码点 |
| `priority` | 可选，`低` / `中` / `高`，缺省 `中` |
| `submitter` | 必填，1–40 码点 |
| `createdAt` | 服务端生成，ISO-8601 UTC 毫秒（`2026-12-02T12:59:07.123Z`） |

校验顺序固定 `title → description → priority → submitter`，`400` 响应必带 `field`。

### 状态机

```
待处理 --(目标=处理中)--> 处理中 --(目标=已解决)--> 已解决
```

只允许前进一级，`已解决` 为终态；同状态重复提交 `409 SAME_STATUS`，跳级/回退/终态变更 `409 INVALID_TRANSITION`。

### 错误体

```json
{ "code": "VALIDATION_ERROR", "message": "title 不能为空", "field": "title" }
```

| HTTP | code | 场景 |
| --- | --- | --- |
| 400 | `VALIDATION_ERROR` | 字段/参数非法、分页越界（`page=0`、`pageSize=101`）、非正整数 `id` |
| 404 | `NOT_FOUND` | 记录不存在；`/api/**` 下未定义路由 |
| 405 | `METHOD_NOT_ALLOWED` | 已定义路径用了未支持的方法 |
| 409 | `SAME_STATUS` / `INVALID_TRANSITION` | 状态冲突 |
| 503 | `SERVICE_UNAVAILABLE` | 连接池排队超时 / 队列已满 / 语句超时 / 数据库不可达；快速失败，不暴露 SQL 与堆栈 |
| 500 | `INTERNAL` | 未捕获异常，响应不含堆栈/SQL/连接串 |

### curl 验收示例

```bash
BASE=http://127.0.0.1:8080

# 健康检查
curl -s $BASE/api/health

# 创建（201）
curl -s -X POST $BASE/api/tickets -H 'Content-Type: application/json' \
  -d '{"title":"打印机无法连接","description":"3 楼会议室打印机离线","priority":"高","submitter":"客服一组"}'

# 列表筛选（按状态 + 分页）
curl -s -G $BASE/api/tickets --data-urlencode 'status=待处理' -d 'page=1' -d 'pageSize=20'

# 详情
curl -s $BASE/api/tickets/1

# 流转：待处理 → 处理中（200）；跳级到已解决会 409
curl -s -X POST $BASE/api/tickets/1/transition -H 'Content-Type: application/json' -d '{"status":"处理中"}'

# 兼容入口（与上面等价）
curl -s -X PATCH $BASE/api/tickets/1/status -H 'Content-Type: application/json' -d '{"status":"已解决"}'
```

## 5. 测试

```bash
cd server
export DB_HOST=127.0.0.1 DB_PORT=3306 DB_USER=ticket DB_PASSWORD=change_me DB_NAME=knot_ticket
npm test                       # node --test --test-concurrency=1 tests/*.test.js
```

- 三个需要数据库的测试文件共用同一个测试库 `knot_ticket_test`，所以 `npm test` 以
  `--test-concurrency=1` 串行执行文件；单独跑某个文件也可用 `npm run test:pagination` / `npm run test:pool`。
- `tests/validate.unit.test.js`：纯函数（码点长度、枚举、分页、状态机矩阵），不需要数据库。
- `tests/api.e2e.test.js`：连**真实 MySQL 8**（默认使用独立测试库 `knot_ticket_test`，`before` 里自动建库建表、`after` 清库），覆盖创建、列表筛选、分页越界、非法流转、终态、404、双入口等价、并发只前进一级、CORS、注入串按文本处理。
- `tests/pagination.deep.test.js`（F-01 回归）：包装真实连接记录每条 SQL，验证极端页（`page=2^53-1`）与越界页只执行 `COUNT(*)` 就短路返回准确 `total` + 空 `items`，界内页仍正常带 `OFFSET`，`offset` 始终为安全整数。
- `tests/pool.bounds.test.js`（F-02 回归）：真实 MySQL 上验证 `queueLimit`/`connectTimeout` 有界、池耗尽与队列满在约 2 秒内 503（不挂起、不 500）、语句超时后连接被丢弃且服务可继续、迟到连接归还、恢复后连续请求全部 200。
- `tests/static.safety.test.js`（评审 r1/r2/r4 回归，不需要数据库）：静态根同前缀兄弟目录不可读（`/..%2f<兄弟文件>` 必须 404）、畸形百分号编码与 NUL 路径返回 4xx 而非 5xx、条件更新命中 0 行时按最新状态重新分类 409（终态 `INVALID_TRANSITION` / 已是目标态 `SAME_STATUS`）。

前端键转换往返测试：

```bash
cd frontend && npm run test:keys
```

## 6. 性能与演示数据

```bash
cd server
node scripts/seed.js --count 10000 --clear        # 灌 1 万条虚构工单
node scripts/loadtest.js --concurrency 50 --duration 20   # 列表接口 P50/P95/P99
node scripts/loadtest.js --concurrency 50 --duration 10 --page 99999   # 深分页不退化（F-01）
```

`loadtest.js` 压 `GET /api/tickets?status=…&page=<page>&pageSize=<pageSize>`（默认 1/20）；脚本在 P95 > 200ms 时以退出码 2 失败。
`--page 99999` 用于验证越界页走短路分支：应与第 1 页同量级，且不出现 5xx。

## 7. 前端行为要点

- 三栏徽标各取自己状态的 `total`（每次刷新 1 次列表 + 2 次 `pageSize=1` 计数，共 3 次请求）。
- 新建成功后自动回到「待处理」第 1 页并刷新；流转成功后保持当前筛选、抽屉不关闭。
- 详情抽屉：已解决不渲染「推进到下一状态」；`409` 在抽屉内联展示后端原文并静默重取详情。
- 接口失败显示错误条 + 重试；三栏徽标显示 `—`（不用旧值冒充）。
- 断点：`>=1280px` 三栏并排；`901–1279px` 自适应；`<=900px` 单列堆叠且无横向滚动。
- 交互元素全部原生 `button`/`input`，有可见 `:focus-visible` 轮廓；弹窗支持 `Esc` 关闭并在打开时聚焦首字段。

## 8. 部署注意

- 生产域名不写死在代码里：CORS 白名单与 `VITE_API_BASE` 均由部署注入。
- 前后端不同源时，构建期设置 `VITE_API_BASE=https://api.example.internal/api`，并把前端站点 origin 加入 `CORS_ALLOWED_ORIGINS`。
- 前端产物资源为相对路径（`base: './'`），可放在任意子路径下托管。
- MySQL 连接、端口、静态目录全部来自环境变量；仓库内 `.env.example` 只含占位值。
