// CORS：env 注入白名单 + 精确匹配回显；非白名单不回显 ACAO；OPTIONS /api/** 恒 204。
import { randomUUID } from 'node:crypto';

export const DEFAULT_ALLOWED_ORIGINS = 'http://localhost:5173,http://127.0.0.1:5173';

export function parseOrigins(csv) {
  return String(csv || '')
    .split(',')
    .map((s) => s.trim())
    .filter(Boolean);
}

export function createCorsMiddleware(csv) {
  const allowed = new Set(parseOrigins(csv || process.env.CORS_ALLOWED_ORIGINS || DEFAULT_ALLOWED_ORIGINS));

  return function corsMiddleware(req, res, next) {
    const origin = req.headers.origin;
    const isApi = (req.path || '').startsWith('/api');

    if (isApi) {
      res.setHeader('Vary', 'Origin');
      if (origin && allowed.has(origin)) {
        res.setHeader('Access-Control-Allow-Origin', origin);
        res.setHeader('Access-Control-Allow-Methods', 'GET,POST,PATCH,OPTIONS');
        res.setHeader('Access-Control-Allow-Headers', 'Content-Type');
        res.setHeader('Access-Control-Max-Age', '600');
      }
      if (req.method === 'OPTIONS') {
        return res.status(204).end();
      }
    }
    return next();
  };
}

export function requestIdMiddleware(req, res, next) {
  req.requestId = req.headers['x-request-id'] || randomUUID();
  res.setHeader('X-Request-Id', req.requestId);
  next();
}
