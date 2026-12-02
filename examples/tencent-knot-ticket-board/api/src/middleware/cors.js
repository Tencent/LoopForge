'use strict';

// CORS（FR-6 / design.md §1.5）：仅允许配置来源；OPTIONS /api/* 预检返回 204。
function corsMiddleware(allowedOrigin) {
  return function cors(req, res, next) {
    const origin = req.headers.origin;
    if (allowedOrigin && origin === allowedOrigin) {
      res.setHeader('Access-Control-Allow-Origin', allowedOrigin);
      res.setHeader('Vary', 'Origin');
    }

    if (req.method === 'OPTIONS' && req.path.startsWith('/api/')) {
      res.setHeader('Access-Control-Allow-Methods', 'GET, POST, PATCH, OPTIONS');
      res.setHeader('Access-Control-Allow-Headers', 'Content-Type');
      res.setHeader('Access-Control-Max-Age', '600');
      return res.status(204).end();
    }
    return next();
  };
}

module.exports = { corsMiddleware };
