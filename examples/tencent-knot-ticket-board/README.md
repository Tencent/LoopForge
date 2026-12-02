# 客户工单看板

同一套案例支持后端、前端和全栈三种验收范围。Vue 3 看板、Express API 和 MySQL 8 使用同一份[工单接口契约](contract/README.md)。全栈镜像从同一地址提供页面和 API，数据保存在 Compose 的命名卷中。示例面向使用虚构数据的单租户内网环境。

## 启动全栈

在本目录执行以下命令。第一次启动前生成本地数据库口令。

```sh
(umask 077; test -f .env || printf 'DB_PASSWORD=%s\n' "$(openssl rand -hex 24)" > .env)
docker compose up -d --build --wait
```

浏览器打开 <http://127.0.0.1:8787>。首次使用时列表为空，点击「新建工单」即可录入。用 `TICKET_PORT` 更改宿主端口。通过 `docker compose stop` 暂停，`docker compose start` 继续。更换持久卷的已初始化数据库口令需同步更新数据库账户。

## 按范围验收

从本目录运行。后端和全栈检查应指向本例的专用 Compose 实例，两者都会新建虚构工单，并直接从 MySQL 读回。使用自定义 Compose 项目、环境文件或端口时设置 `COMPOSE_PROJECT_NAME`、`COMPOSE_ENV_FILES` 和 `TICKET_URL`。所有浏览器截图与 JSON 结果写入本地 `evidence/`，可通过 `TICKET_EVIDENCE` 更改路径。

| 范围 | 运行方式 | 实际检查 |
| --- | --- | --- |
| 后端 | `node tests/verify.mjs backend` | API、筛选、错误码、状态机、MySQL |
| 前端 | `node tests/verify.mjs frontend` | 页面创建、分栏、详情及状态流转、900px 宽度 |
| 全栈 | `node tests/verify.mjs fullstack` | 真实 API、浏览器创建和两次流转、逐次 SQL 读回、错误重试 |

需要 Node 22。首次运行浏览器检查时执行 `npm ci --prefix tests` 和 `(cd tests && npx playwright install chromium)`。也可用 `CHROME_PATH` 指定已安装的 Chrome。前端单独运行时执行 `npm ci --prefix web` 和 `VITE_USE_MOCK=true npm run dev --prefix web -- --host 127.0.0.1`，再使用 `TICKET_URL=http://127.0.0.1:5173` 运行前端检查。模拟数据只在显式启用后生效。生产构建命令为 `npm run build --prefix web`，默认 API 基址是同源的 `/api`，也可在构建时配置 `VITE_API_BASE`。

API 单元测试通过 `npm ci --prefix api && npm run test:unit --prefix api` 执行。API 数据库测试会清空工单表，要求单独的、名称以 `_test` 结尾的测试库，并显式提供数据库连接变量。性能脚本位于 `api/test/perf/`，可在隔离的测试库造数后测量真实 HTTP 延迟。
