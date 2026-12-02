'use strict';

// 结构化应用错误；error 中间件统一映射为对外 JSON（NFR-3：不外泄堆栈/SQL）。
class AppError extends Error {
  constructor(status, code, message, field) {
    super(message);
    this.name = 'AppError';
    this.status = status;
    this.code = code;
    if (field !== undefined) this.field = field;
  }
}

const Errors = {
  validation: (message, field) => new AppError(400, 'VALIDATION_ERROR', message, field),
  notFound: () => new AppError(404, 'NOT_FOUND', '工单不存在'),
  illegalTransition: (from, to) =>
    new AppError(409, 'ILLEGAL_TRANSITION', `不允许从 ${from} 直接变更为 ${to}`),
  dependencyUnavailable: () =>
    new AppError(503, 'DEPENDENCY_UNAVAILABLE', '服务暂时不可用'),
  internal: () => new AppError(500, 'INTERNAL_ERROR', '服务器内部错误'),
};

module.exports = { AppError, Errors };
