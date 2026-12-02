# 客户工单看板 · 接口契约（冻结版）

- 契约版本：`v1.0-frozen`
- 冻结节点：`tencent-adaptive-design`（冻结交付设计与接口）
- 冻结时间：2026-12-02T12:59Z
- 适用工作项：`issue-1796215728985458411`
- 适用交付范围：`delivery-scope.json` → `mode = "fullstack"`（本契约同时约束后端与前端；`backend` / `frontend` 单端模式复用同一份契约，只裁剪「本端需实现」的条目）
- 契约正文唯一副本：本文件；案例内副本 `LoopForge/examples/tencent-knot-ticket-board/contract/interface-contract.md`（字节一致，SHA-256 见 §12）
- 权威顺序：本契约 > `requirement.md` §2 > 两段原始需求。冲突时以本契约 §11「决策登记」为准，并在最终报告登记偏差。

> 本契约的职责是**消灭跨端分歧**：凡两个实现都能自称合规的地方，这里都只留一个口径。任何实现若与本契约不一致，判定为**失败**，不得以「需求没写清楚」为由改判。

---

## 1. 值域、类型与转换

### 1.1 线上值（HTTP 请求/响应）

| 概念 | 线上取值（唯一权威） | 默认值 |
| --- | --- | --- |
| `status` | `待处理` \| `处理中` \| `已解决` | 创建时 `待处理` |
| `priority` | `低` \| `中` \| `高` | 创建时 `中` |

- 线上**只允许**这三个中文字面值；出现 `pending`/`in_progress`/`resolved`、`low`/`medium`/`high`、大小写变体、带空格值，一律 `400`（`field` 分别为 `status` / `priority`）。
- 中文字符串在响应中**不得**被转义为 `\uXXXX`、不得出现 `?` 或乱码；连接、库、表三层字符集均为 `utf8mb4`。

### 1.2 UI 内部键（只存在于客户端）

| 概念 | 内部键 | 线上值 |
| --- | --- | --- |
| status | `pending` | `待处理` |
| status | `in_progress` | `处理中` |
| status | `resolved` | `已解决` |
| priority | `low` | `低` |
| priority | `medium` | `中` |
| priority | `high` | `高` |

转换规则（冻结）：

- 转换**只发生在 API 客户端边界**：`src/api/client.ts` 的请求出参调用 `toWire*`，响应入参调用 `fromWire*`。
- 组件、路由状态、`data-testid`、CSS 类名只用内部键；**任何组件不得直接拼中文值发请求**。
- 未知线上值（后端新增枚举）→ 客户端抛可展示错误并计入错误条，**不得**静默映射成默认值。
- 反向映射表必须穷尽且双向唯一；实现上放在单一 `src/keys.ts`，由单元测试断言 `fromWire(toWire(k)) === k` 对全部 5 个键成立。

### 1.3 字段类型与长度口径

| 字段 | 类型 | 必填 | 长度 | 计数口径 |
| --- | --- | --- | --- | --- |
| `id` | JSON `number`（DB `BIGINT UNSIGNED`） | 服务端生成 | — | 客户端按 number 处理，不转字符串 |
| `title` | `string` | 是 | 1–80 | **Unicode 码点**（`Array.from(s).length`；1 个 emoji 计 1） |
| `description` | `string` | 是 | 1–2000 | 同上 |
| `submitter` | `string` | 是 | 1–40 | 同上 |
| `priority` | `string` | 否 | 枚举 | 见 §1.1 |
| `status` | `string` | 服务端维护 | 枚举 | 见 §1.1、§4 |
| `createdAt` | `string` | 服务端生成 | 定长 | ISO-8601 UTC，毫秒 3 位，形如 `2026-12-02T12:59:07.123Z` |

补充冻结：

- 长度按**原始字符串**计算，**不做 trim**；`title` 等字段原样入库、原样返回（前后空格保留）。
- 但「仅由空白字符组成」的字符串视为空 → `400`，`field` 为该字段名（正则 `^\s*$`）。
- `createdAt` 由数据库生成（UTC），接口序列化为 `toISOString()`；前端用本地时区渲染为 `YYYY-MM-DD HH:mm`，**不参与**任何比较逻辑。
- 排序、分页游标一律用数据库 `created_at` + `id`，不用前端时间。

---

## 2. 通用约定

| 项 | 冻结规则 |
| --- | --- |
| Base path | 所有业务接口以 `/api` 开头；`VITE_API_BASE` 未配置时前端默认 `/api`（相对路径） |
| 编码 | 请求 `Content-Type: application/json; charset=utf-8`（POST/PATCH 必须带）；响应 `Content-Type: application/json; charset=utf-8` |
| 请求体 | 必须是 JSON 对象；不是对象/解析失败 → `400`，`field = "body"` |
| 未知字段 | 请求体多余字段**忽略**（不报错、不入库） |
| 未知查询参数 | 忽略 |
| 重复查询参数 | 同名参数出现多次 → `400`，`field` 为该参数名（不做「取第一个」的隐式约定） |
| 空字符串参数 | `status=`、`priority=`、`page=`、`pageSize=` 的空串**等同未传**（使用默认值/不过滤）。前端仍必须**省略**空参数，不得主动发 `status=` |
| 参数编码 | 中文查询值必须 URL 编码（`待处理` → `%E5%BE%85%E5%A4%84%E7%90%86`）；服务端按 UTF-8 解码 |
| 成功响应体 | 只含契约列出的字段；客户端必须忽略未知多余字段（向后兼容） |
| 幂等性 | 读接口天然幂等；写接口 `POST /api/tickets` 非幂等（重复提交产生多条） |
| 静态资源 | `/api/**` 之外的路径由同源静态托管处理（§7） |

### 2.1 统一错误体（所有非 2xx 响应）

```json
{ "code": "VALIDATION_ERROR", "message": "title 不能为空", "field": "title" }
```

| 字段 | 类型 | 出现条件 |
| --- | --- | --- |
| `code` | string，枚举见 §5 | 恒有 |
| `message` | string，**中文、可直接展示** | 恒有；不得包含堆栈、SQL、连接串、表名 |
| `field` | string | **仅 400** 必填；`body` 表示整体请求体；其余为具体字段/参数名 |

- 响应**不得**出现 `stack`、`sql`、`errno`、`sqlMessage`、`code: 'ER_...'` 等内部信息。
- 全局异常处理器兜底：未捕获异常 → `500 {"code":"INTERNAL","message":"服务暂不可用"}`，原始错误只写服务端日志（含 requestId），不回包。

---

## 3. 接口清单

### A1 · `GET /api/health`

- 请求：无参数。
- 成功：`200`，响应体**恰好**为 `{"status":"ok"}`（不得附加字段，便于 `curl` 精确断言）。
- 语义：仅探活，**不查数据库**（数据库故障不应导致进程被探活摘除，DB 健康由 §9 部署项单独检查）。
- 无 404/400。

```bash
curl -s -i http://127.0.0.1:8080/api/health
# HTTP/1.1 200 OK
# Content-Type: application/json; charset=utf-8
# {"status":"ok"}
```

### A2 · `GET /api/tickets`

查询参数（全部可选，全部可组合）：

| 参数 | 类型 | 取值 | 默认 | 非法时 |
| --- | --- | --- | --- | --- |
| `status` | string | `待处理`/`处理中`/`已解决` | 不筛选 | `400` `field=status` |
| `priority` | string | `低`/`中`/`高` | 不筛选 | `400` `field=priority` |
| `page` | integer | ≥ 1 | `1` | `400` `field=page` |
| `pageSize` | integer | 1–100 | `20` | `400` `field=pageSize` |

- 整数字面量规则：`/^\d+$/`，且 `1 <= value`（`pageSize` 另有 `<= 100`）。`1.5`、`abc`、`-1`、`+1`、`1e3`、空串以外的空白 → `400`。
- **越界一律 400，不收敛**（`page=0`、`pageSize=0`、`pageSize=101` 均 400 且带字段名）。此条为 R7 的唯一裁定。
- 多个筛选条件按 **AND** 组合。
- 排序：`created_at DESC, id DESC`（同一毫秒的多条记录用 `id` 保证稳定顺序）。
- 分页：`LIMIT ? OFFSET ?`，`OFFSET = (page - 1) * pageSize`；**页号超过末页 → `200`，`items: []`，`total` 仍为筛选命中总数**（不是 400）。

成功响应：

```json
{
  "total": 42,
  "items": [
    {
      "id": 42,
      "title": "打印机无法连接",
      "description": "3 楼会议室打印机离线",
      "priority": "高",
      "status": "待处理",
      "submitter": "客服一组",
      "createdAt": "2026-12-02T12:59:07.123Z"
    }
  ]
}
```

- `total` = 命中筛选条件的总行数（与分页无关，`number`）。
- `items` = 当前页完整对象数组，元素字段与 A4/A5 返回**完全同形**（同一序列化函数）。
- `total = 0` 时 `items` 必须是 `[]`，不得为 `null`。

```bash
curl -s -G 'http://127.0.0.1:8080/api/tickets' \
  --data-urlencode 'status=待处理' -d 'page=1' -d 'pageSize=20'
```

### A3 · `POST /api/tickets`

请求体：

| 字段 | 必填 | 规则 |
| --- | --- | --- |
| `title` | 是 | string，码点 1–80，非全空白 |
| `description` | 是 | string，码点 1–2000，非全空白 |
| `priority` | 否 | 枚举；**缺省 / `null` / `""` → `中`** |
| `submitter` | 是 | string，码点 1–40，非全空白 |

- 校验顺序固定：`title` → `description` → `priority` → `submitter`，**返回第一个失败字段**（保证同一非法请求每次返回同一 `field`，可断言）。
- 类型错误（数字/布尔/数组/对象）→ `400`，同一 `field`。
- `400` 报文必须包含字段名，示例（三种文案各自独立，不拼在一个 body 里）：
  - `{"code":"VALIDATION_ERROR","message":"title 不能为空","field":"title"}`
  - `{"code":"VALIDATION_ERROR","message":"title 长度需为 1-80","field":"title"}`
  - `{"code":"VALIDATION_ERROR","message":"priority 只能是 低/中/高","field":"priority"}`
- 成功：**`201`**，返回**完整工单对象**（含 `id`、`createdAt`、`status: "待处理"`），与 A2 `items[]`、A4 同形。前端从响应取 `id`（I1 依赖）。

```bash
curl -s -i -X POST 'http://127.0.0.1:8080/api/tickets' \
  -H 'Content-Type: application/json' \
  -d '{"title":"打印机无法连接","description":"3 楼会议室打印机离线","priority":"高","submitter":"客服一组"}'
```

### A4 · `GET /api/tickets/{id}`

- `id` 解析：`/^\d+$/` 且 `> 0` 且 `<= 9007199254740991`；不满足 → `400`，`field = "id"`。
- 命中 → `200` 完整对象（同 A3 形状）。
- 不存在 → `404` `{"code":"NOT_FOUND","message":"工单不存在"}`（无 SQL/表名/堆栈）。

### A5 · `POST /api/tickets/{id}/transition`

请求体：`{"status":"处理中"}`（目标状态）。

- `status` 必填、必须是 §1.1 三个值之一；缺失/非字符串/非法值 → `400`，`field = "status"`。
- 判定顺序（冻结，顺序本身是契约）：**① 请求体校验 400 → ② 对象缺失 404 → ③ 目标==当前 409 `SAME_STATUS` → ④ 当前为`已解决` 409 `INVALID_TRANSITION` → ⑤ 非「前进一级」 409 `INVALID_TRANSITION` → ⑥ 条件更新成功 200**。
- 成功：`200`，返回**完整对象**（推进后的 `status` + 原有全部字段，`createdAt` 不变）。
- 并发：必须用**条件更新**（`UPDATE ... SET status=? WHERE id=? AND status=?`）保证只前进一级；不能「先查后无条件写」。并发下同一工单只允许一次 `200`，其余为 `409`（或 `404` 若被删，本期无删除接口，实际为 `409`）。

### A6 · `PATCH /api/tickets/{id}/status`

- **与 A5 完全等价**：同一请求体、同一判定顺序、同一响应形状、**同一行记录**。
- 实现约束：两个路由**必须指向同一个 handler 函数**（同一段业务逻辑，不得复制粘贴两份）；`POST /tickets/{id}/transition` 与 `PATCH /tickets/{id}/status` 作用于同一 `tickets` 行。
- 兼容期：本期为**长期并存入口**（不设下线时间、不做告警）；前端统一使用 A5，A6 在 README 标注为兼容别名。
- 对同一 `id` 交替调用 A5/A6，状态序列必须连续（B9）：`待处理 -A5→ 处理中 -A6→ 已解决`。

### A7 · `OPTIONS /api/**`

- 对任意 `/api/` 前缀路径的预检：`204`，无响应体。
- 白名单内 `Origin` 的响应头（冻结集合）：

| 响应头 | 值 |
| --- | --- |
| `Access-Control-Allow-Origin` | 回显该 `Origin`（精确匹配，不回显 `*`） |
| `Access-Control-Allow-Methods` | `GET,POST,PATCH,OPTIONS` |
| `Access-Control-Allow-Headers` | `Content-Type` |
| `Access-Control-Max-Age` | `600` |
| `Vary` | `Origin` |

- 非白名单 `Origin`：仍 `204`，但**不返回** `Access-Control-Allow-Origin`（浏览器自行拦截；不得回显任意 Origin，也不得用 `*`）。
- 无 `Origin` 头的 `OPTIONS` → `204`（仅作探活，不返回 CORS 头）。
- 白名单来源：环境变量 `CORS_ALLOWED_ORIGINS`（逗号分隔，按 `scheme://host:port` 精确匹配）；未配置时默认 `http://localhost:5173,http://127.0.0.1:5173`。生产域名**不写死在代码里**，由部署注入。
- 实际请求（GET/POST/PATCH）同样按白名单回显 `Access-Control-Allow-Origin`；同源部署时浏览器不发 CORS，不受影响。

```bash
# 白名单内 → 204 + ACAO
curl -s -i -X OPTIONS 'http://127.0.0.1:8080/api/tickets' \
  -H 'Origin: http://localhost:5173' \
  -H 'Access-Control-Request-Method: POST' \
  -H 'Access-Control-Request-Headers: content-type'
# 非白名单 → 204 且无 Access-Control-Allow-Origin
curl -s -i -X OPTIONS 'http://127.0.0.1:8080/api/tickets' -H 'Origin: http://evil.example'
```

---

## 4. 状态机（唯一裁定）

```
待处理 --(目标=处理中)--> 处理中 --(目标=已解决)--> 已解决
```

| 当前 \ 目标 | `待处理` | `处理中` | `已解决` |
| --- | --- | --- | --- |
| `待处理` | `409 SAME_STATUS` | **`200`** | `409 INVALID_TRANSITION`（跳级） |
| `处理中` | `409 INVALID_TRANSITION`（回退） | `409 SAME_STATUS` | **`200`** |
| `已解决` | `409 INVALID_TRANSITION`（终态） | `409 INVALID_TRANSITION`（终态） | `409 SAME_STATUS` |

- 只允许「前进一级」；`已解决` 为终态，任何目标都不得变更为其他状态。
- **同状态重复提交 = 409（非幂等 200）**。此条为 R6 的唯一裁定：重复点击「推进」必须被识别为冲突并展示提示，不得静默成功。
- 冲突报文（`message` 逐字冻结，前端直接展示）：

| 场景 | `code` | `message` |
| --- | --- | --- |
| 目标 == 当前 | `SAME_STATUS` | `工单当前已是「{当前状态}」，无需重复变更` |
| 跳级（待处理→已解决） | `INVALID_TRANSITION` | `不能从「待处理」直接变更到「已解决」，只允许前进一级` |
| 回退（处理中→待处理） | `INVALID_TRANSITION` | `不能从「处理中」变更到「待处理」，只允许前进一级` |
| 终态（已解决→任意） | `INVALID_TRANSITION` | `工单已解决，不能再变更状态` |

---

## 5. 错误码总表

| HTTP | `code` | 触发 | 必带字段 |
| --- | --- | --- | --- |
| 400 | `VALIDATION_ERROR` | 字段/参数缺失、类型错误、长度越界、枚举非法、分页越界、`id` 非正整数、请求体非 JSON 对象 | `field` |
| 404 | `NOT_FOUND` | `id` 为正整数但记录不存在；`/api/**` 下未定义路由返回 JSON 404（不得落到 SPA 的 HTML） | — |
| 409 | `SAME_STATUS` | 目标状态 == 当前状态 | — |
| 409 | `INVALID_TRANSITION` | 跳级、回退、终态再变更 | — |
| 500 | `INTERNAL` | 未捕获异常 | —（无 `field`，无堆栈/SQL/连接串） |
| 405 | `METHOD_NOT_ALLOWED` | 已存在路径用了未定义方法（如 `DELETE /api/tickets/1`） | — |

前端对错误的处理口径（冻结）：

| 响应 | 处理位置 | 展示 |
| --- | --- | --- |
| `400`（新建弹窗） | 弹窗字段错误区 | 按 `field` 标红对应输入框 + `message` |
| `400`（其他） | 错误条 | `message` |
| `404` | 错误条 | `message`（如「工单不存在」） |
| `409` | **详情抽屉内联提示区**（不与错误条混用） | 逐字展示 `message`，随后静默重取该工单详情同步状态 |
| `5xx` / 网络失败 | 错误条 + 重试按钮 | 固定文案「服务暂不可用，请重试」（可附 `message`），**不得**显示为「非法流转」 |

---

## 6. 查询、筛选与分页（前端取数口径）

### 6.1 三栏徽标计数（R2 的唯一裁定）

刷新序列（`refresh()`，页面加载 / 点击刷新 / 新建成功 / 流转成功后统一调用）：

1. 对**当前选中状态**发 1 次列表请求：`GET /api/tickets?status=<选中状态>&page=<当前页>&pageSize=20` → 取 `items`、`total`；该栏徽标 = 该 `total`。
2. 对**另外两个状态**各发 1 次计数请求：`GET /api/tickets?status=<X>&page=1&pageSize=1` → 徽标 = 响应 `total`（**不使用** `items`）。
3. 合计每次刷新 **3 次请求**；三个徽标都来自各自状态的 `total`，**不得**用一次 `total` 复用到三栏，也不得新增统计接口。

- **新建成功后**：`selectedStatus` 重置为 `待处理`、`page` 重置为 `1`，再执行 `refresh()`，确保新工单出现在当前列表（F5 判据；否则在「已解决」栏新建会「看不见新工单」）。
- **流转成功后**：保持当前 `selectedStatus` 与 `page` 不变，仅 `refresh()` 并重取抽屉详情；工单可能因状态变化离开当前筛选列表，属预期行为，不得自动改选筛选。

- 任一计数请求失败 → 对应徽标显示 `—`（不得显示 0 或旧值冒充），并置错误条。
- 徽标与列表的 `total` 一致性判定：F3 断言「点击某栏后，该栏徽标 == 该栏列表响应的 `total`」；三栏徽标同屏时允许存在毫秒级时序差，但刷新后必须收敛。
- 性能口径：P95 只针对 `GET /api/tickets?status=…&page=1&pageSize=20`（1 万行、50 并发），不把 3 次刷新合并成一个指标。

### 6.2 分页器

- 展示「第 X / Y 页，共 N 条」，`Y = max(1, ceil(total / pageSize))`。
- 第 1 页禁用「上一页」；`page >= Y` 禁用「下一页」；`total = 0` 时两者都禁用并展示空态。
- 切换状态栏时 `page` 重置为 1；切换分页只重发当前状态的列表请求（该栏徽标取同一次响应的 `total`），另两栏徽标不重发。

### 6.3 空参数省略（客户端硬约束）

- `status` / `priority` 为「全部/不筛选」时，参数必须**不出现**在 URL 中，不得拼成 `status=`。
- `page` / `pageSize` 始终显式发送（默认值 1 / 20）。
- 服务端对空串按「未传」处理（§2），以兼容手写 curl；这是容错，不是允许客户端发空串。

---

## 7. 同源托管与配置

| 项 | 冻结方案 |
| --- | --- |
| 生产/验收形态 | 单进程（API）同端口托管前端构建产物 + `/api`：`GET /` → `dist/index.html`，`GET /assets/*` → 静态文件，`GET /api/**` → API |
| SPA 回退 | 非 `/api/**`、非静态文件的 GET → 返回 `index.html`（200）；`/api/**` 未定义路由 → JSON 404（**禁止**回退成 HTML） |
| 构建产物路径 | 前端 `vite build` 使用 `base: './'`，`dist/index.html` 内资源为相对路径（`./assets/...`），可放在任意子路径托管 |
| 开发期 | Vite dev server `:5173`，`server.proxy['/api'] → http://127.0.0.1:8080`；`VITE_API_BASE` 默认 `/api` |
| 部署期切换 | 若前后端不同源，`VITE_API_BASE` 显式设为 API 前缀（构建期注入），并依赖 §A7 的 CORS 白名单 |
| 环境变量（后端） | `PORT`（默认 8080）、`DB_HOST`、`DB_PORT`、`DB_USER`、`DB_PASSWORD`、`DB_NAME`、`CORS_ALLOWED_ORIGINS`、`STATIC_DIR`（前端产物目录，默认 `frontend/dist`，由部署注入） |
| 环境变量（前端） | `VITE_API_BASE`（默认 `/api`）、`VITE_USE_MOCK`（默认未设置 = 关闭；仅字面量 `"true"` 时启用） |
| Mock 可识别 | 启用 mock 时页面顶部显示固定标识「模拟数据（未连接后端）」，且网络面板无 `/api` 请求；**mock 结果不作为任何验收证据** |

---

## 8. 前端必须实现的行为契约（与接口强相关部分）

| 编号 | 行为 | 判定 |
| --- | --- | --- |
| U1 | 三栏默认选中「待处理」；点击切换即按该状态请求（`status` 参与 URL） | 网络面板可见 `status=%E5%BE%85%E5%A4%84%E7%90%86` 等 |
| U2 | 列表行字段：标题、优先级标签（高=红 `#d93025`、中=橙 `#e8710a`、低=灰 `#5f6368`）、提交人、创建时间（本地 `YYYY-MM-DD HH:mm`） | 截图/DOM 断言 |
| U3 | 新建弹窗 4 字段前端校验与 §1.3 完全一致；校验失败**不发请求**（网络面板零 `POST /api/tickets`） | F4 |
| U4 | 提交成功 → 关闭弹窗 + 调 `refresh()`（§6.1，3 次请求） | F5 |
| U5 | 详情抽屉展示全部 7 个字段；`status=已解决` 不渲染「推进到下一状态」按钮 | F6 |
| U6 | 点击「推进到下一状态」→ `POST /api/tickets/{id}/transition`，body `{"status":"<当前状态的后继中文值>"}`，**由客户端内部键映射得出** | 网络面板 body 为中文 |
| U7 | 409 → 抽屉内联展示 `message` 原文，并重取详情同步；按钮按新状态显隐 | F7 |
| U8 | 空列表 → 引导文案 + 新建按钮；接口失败 → 错误条 + 重试按钮（重试重新走 `refresh()`） | F8 |
| U9 | 布局：`>=1280px` 三栏并排；`901–1279px` 至多两栏或纵向堆叠；`<=900px` 单列堆叠；全局 `scrollWidth <= clientWidth` | F9 |
| U10 | 按钮为原生 `button`（可 Tab 聚焦、有可见 focus 样式）；弹窗 `Esc` 关闭，打开时焦点移入弹窗 | F10 |
| U11 | 未设置 `VITE_USE_MOCK` 时走真实 API（构建产物内不得内置 mock 数据为默认路径） | F11 |
| U12 | 推进成功后**抽屉保持打开**，展示响应返回的完整对象（新状态 + 全部字段）；`已解决` 时按钮消失；不自动关闭抽屉（I2 需在同一抽屉内连续推进两次） | I2 |

---

## 9. 部署与探活

- `docker compose up -d --build` 启动 `mysql` + `api` 两个服务；`api` 依赖 `mysql` 健康检查（`mysqladmin ping` 或 `healthcheck`）通过后再启动。
- MySQL 参数冻结：`--character-set-server=utf8mb4 --collation-server=utf8mb4_0900_ai_ci`，库 `CREATE DATABASE ... CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci`。
- 初始化 DDL 由 `api` 启动时执行（或 compose 首次挂载执行），**必须幂等**（`CREATE TABLE IF NOT EXISTS`），重复执行不报错、不丢数据。
- 探活：`GET /api/health` → `{"status":"ok"}`；容器 healthcheck 使用该端点。
- 配置全部从环境变量注入，仓库内 `.env.example` 只放占位值，不含真实凭据。

---

## 10. 跨端一致性硬断言（集成验收 I1–I4 的接口依据）

| 断言 | 证据 |
| --- | --- |
| 浏览器创建的工单 `id`，在 `POST` 响应、`GET /api/tickets/{id}` 响应、`SELECT * FROM tickets WHERE id=?` 三处一致 | 三份原始输出 |
| 两次推进的响应均为 `200` 且返回完整对象，`status` 依次为 `处理中`、`已解决` | 两次 `curl`/网络面板记录 |
| 每次推进后：该状态徽标 `total`、列表 `items[].status`、SQL `SELECT status` 三者一致 | 截图 + SQL 输出 |
| `已解决` 后再调流转 → `409`，且 UI 无推进按钮 | `curl` 输出 + 截图 |
| 所有请求与页面同 host（同源） | 浏览器地址栏 + 网络面板 Origin |
| 契约副本与案例副本 SHA-256 一致 | `sha256sum` 双向输出 |

---

## 11. 决策登记（本节点对上游未决项的裁定）

| 编号 | 上游问题 | 本契约裁定 | 依据/理由 |
| --- | --- | --- | --- |
| D1 | R7 分页越界：400 还是收敛 | **400 且带字段名** | 与需求 §2.3「非法输入 400」一致；可判定、可用同一断言覆盖 |
| D2 | R6 同状态重复流转 | **409 `SAME_STATUS`** | 让「推进」按钮重复点击产生可见反馈；与「非法流转 409」同族，前端只需一处展示逻辑 |
| D3 | R9 CORS 允许来源 | **显式白名单（env 注入）+ 非白名单不回显** | 白名单与 `*` 在验收上可区分；内网单租户下仍不放开任意来源 |
| D4 | R2 三栏徽标取数 | **3 次请求，各自 `total`** | 不新增接口（形状冻结）；P95 只测列表接口，口径不被放大 |
| D5 | R5 901–1279px 空洞 | **允许 ≤2 栏或堆叠，全局以无横向滚动条为准** | 不引入第三套布局要求，验收可判 |
| D6 | R5/N5 长度计数口径 | **Unicode 码点，不 trim，全空白视为空** | 前后端可用同一实现的等价函数，emoji 与中英混排结果一致 |
| D7 | R3 5xx 用户可见结果 | **`{"code":"INTERNAL","message":"服务暂不可用"}` + 错误条+重试，与 409 分离** | 避免把服务故障展示成业务冲突 |
| D8 | R8 PATCH 兼容期 | **本期长期并存，POST 为前端唯一入口** | 需求要求「完全等价」，未给下线时点，不做额外弃用机制 |
| D9 | R4 「重型 UI 框架」 | **组件库白名单为空；运行时依赖仅 `vue`** | 可判定：`package.json` 依赖列表即证据 |
| D10 | 建库/建表与响应编码 | **UTC 存储 + ISO-8601 `Z` 输出 + utf8mb4 三层一致** | 跨端时间与中文都不产生歧义 |
| D11 | L3 POST 返回形状 | **201 返回完整对象**（含 id/createdAt） | 与 A5/A6「返回完整对象」统一，前端可直接复用 |
| D12 | 空参数与容错 | **客户端省略；服务端把空串当未传** | 兼顾前端硬约束与手工 curl 验收 |
| D13 | `id` 类型与非法 id | **JSON number；非正整数 → 400 `field=id`** | 类型稳定，避免字符串比较分叉 |
| D14 | 页号超末页 | **200 + 空 items** | 分页语义一致，仅「参数越界」是 400 |

---

## 12. 契约副本与校验

- 案例内副本路径：`LoopForge/examples/tencent-knot-ticket-board/contract/interface-contract.md`
- 一致性命令与结果记录在 `design.md` §10；两份文件必须字节一致（`cmp` 无输出，`sha256sum` 相同）。
- 变更控制：本契约冻结后**不得**为实现便利修改。若实测发现契约不可实现，必须在最终报告 §「契约偏差」登记：原文、实际、影响、是否已同步两端，并重新复制副本。

---

## 13. 明确不在本契约内（防止夹带）

登录/角色/权限、附件、通知、评论、多语言、主题、实时推送、外部工单系统、工单编辑/删除、优先级筛选的前端入口（仅服务端能力）、统计接口（未新增）、批量操作。
