# 工单 HTTP 契约

页面默认请求同源的 `/api`。HTTP 请求和响应中的状态取值为「待处理」「处理中」「已解决」，优先级取值为「低」「中」「高」。UI 内部可保留英文键。可选筛选条件为空时省略参数。

| 方法与路径 | 请求 | 成功结果 |
| --- | --- | --- |
| GET /api/health | 无 | 200，`{"status":"ok"}` |
| GET /api/ready | 无 | 数据库可用时 200 |
| POST /api/tickets | title、description、submitter，可选 priority | 201，id 和 createdAt |
| GET /api/tickets | 可选 status、priority、page、pageSize | 200，total、items、page、pageSize |
| GET /api/tickets/{id} | 工单 ID | 200，完整工单 |
| POST /api/tickets/{id}/transition | `{"status":"处理中"}` | 200，更新后的完整工单 |
| PATCH /api/tickets/{id}/status | 与 POST 流转相同 | 同一状态机和响应 |

字符串去除首尾空白后按 Unicode 码点计数，标题 1–80、描述 1–2000、提交人 1–40。新工单初始为待处理，默认中优先级，每次只能前进一步。分页从 1 开始，每页默认 20，最大 100，按创建时间及 ID 降序。非法输入返回 400，缺失工单 404，非法流转 409。错误包含 code、message，字段错误还包含 field。
