// 统一错误类型与错误体（契约 §2.1 / §5）
// 对外只暴露 code / message / field，绝不回传堆栈、SQL、连接串、表名。

export class ApiError extends Error {
  /**
   * @param {number} status HTTP 状态码
   * @param {string} code 机器可读错误码
   * @param {string} message 中文、可直接展示
   * @param {string} [field] 仅 400 必填
   */
  constructor(status, code, message, field) {
    super(message);
    this.name = 'ApiError';
    this.status = status;
    this.code = code;
    this.field = field;
  }

  toBody() {
    const body = { code: this.code, message: this.message };
    if (this.status === 400 && this.field) body.field = this.field;
    return body;
  }
}

export const badRequest = (field, message) =>
  new ApiError(400, 'VALIDATION_ERROR', message, field);

export const notFoundTicket = () => new ApiError(404, 'NOT_FOUND', '工单不存在');

export const sameStatus = (current) =>
  new ApiError(409, 'SAME_STATUS', `工单当前已是「${current}」，无需重复变更`);

export const jumpTransition = (current, target) =>
  new ApiError(
    409,
    'INVALID_TRANSITION',
    `不能从「${current}」直接变更到「${target}」，只允许前进一级`,
  );

export const backwardTransition = (current, target) =>
  new ApiError(
    409,
    'INVALID_TRANSITION',
    `不能从「${current}」变更到「${target}」，只允许前进一级`,
  );

export const terminalTransition = () =>
  new ApiError(409, 'INVALID_TRANSITION', '工单已解决，不能再变更状态');

export const methodNotAllowed = () =>
  new ApiError(405, 'METHOD_NOT_ALLOWED', '该接口不支持此请求方法');

export const apiNotFound = () => new ApiError(404, 'NOT_FOUND', '接口不存在');

export const internalError = () => new ApiError(500, 'INTERNAL', '服务暂不可用');

/**
 * 基础设施不可用（连接池排队超时 / 队列已满 / 语句超时 / 数据库连接失败）→ 503 快速失败。
 * 契约 A1–A7 的既有错误码不变，这是新增的基础设施错误码（implementation.md「契约扩展」）。
 */
export const dbUnavailable = () => new ApiError(503, 'SERVICE_UNAVAILABLE', '服务繁忙，请稍后重试');

/** 统一错误响应装配：ApiError → 契约错误体；其余 → 500 且只记日志。 */
export function errorHandler(err, req, res, _next) {
  if (err instanceof ApiError) {
    return res.status(err.status).json(err.toBody());
  }
  // express.json() 解析失败
  if (err && (err.type === 'entity.parse.failed' || err instanceof SyntaxError)) {
    const bad = badRequest('body', '请求体必须是合法的 JSON 对象');
    return res.status(bad.status).json(bad.toBody());
  }
  if (err && err.type === 'entity.too.large') {
    const bad = badRequest('body', '请求体过大');
    return res.status(bad.status).json(bad.toBody());
  }
  // 原始错误只进服务端日志，含 requestId，便于关联；绝不进响应
  console.error(
    `[${req.requestId || '-'}] unhandled error:`,
    (err && err.stack) || String(err),
    (err && err.sql) || '',
  );
  const internal = internalError();
  return res.status(internal.status).json(internal.toBody());
}
