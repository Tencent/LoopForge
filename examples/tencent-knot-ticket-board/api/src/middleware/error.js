'use strict';

const { AppError, Errors } = require('../domain/errors');

// 统一错误映射（NFR-3）：对外只输出 {code,message,field?}；堆栈/SQL 仅服务端日志。
function errorMiddleware(err, req, res, next) { // eslint-disable-line no-unused-vars
  let appErr = err;

  if (!(err instanceof AppError)) {
    // body-parser 的 JSON 语法错误 → 400，不回显原始片段。
    if (err && err.type === 'entity.parse.failed') {
      appErr = Errors.validation('请求体不是合法的 JSON', 'body');
    } else {
      // 未知异常：服务端记录堆栈，对外脱敏。
      console.error('[error]', err && err.stack ? err.stack : err);
      appErr = Errors.internal();
    }
  } else if (err.status >= 500 || err.code === 'DEPENDENCY_UNAVAILABLE') {
    console.error('[error]', err && err.stack ? err.stack : err);
  }

  const body = { code: appErr.code, message: appErr.message };
  if (appErr.field !== undefined) body.field = appErr.field;
  return res.status(appErr.status).json(body);
}

// 404 兜底（未匹配路由）
function notFoundMiddleware(req, res) {
  return res.status(404).json({ code: 'NOT_FOUND', message: '资源不存在' });
}

module.exports = { errorMiddleware, notFoundMiddleware };
