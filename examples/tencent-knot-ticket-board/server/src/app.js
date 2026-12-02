// 应用装配：JSON 解析 → requestId → CORS → 路由 → /api 404/405 → 静态 → 错误兜底。
// 导出 createApp，便于接口测试直接挂到随机端口。
import express from 'express';
import { createTicketRouter } from './tickets.routes.js';
import { createCorsMiddleware, requestIdMiddleware } from './cors.js';
import { createStaticMiddleware } from './static.js';
import { apiNotFound, badRequest, errorHandler, methodNotAllowed } from './errors.js';

/** 已定义路径 → 允许的方法（用于 405 判定，契约 §5）。 */
const ROUTE_METHODS = [
  { re: /^\/api\/health\/?$/, methods: ['GET', 'OPTIONS'] },
  { re: /^\/api\/tickets\/?$/, methods: ['GET', 'POST', 'OPTIONS'] },
  { re: /^\/api\/tickets\/[^/]+\/?$/, methods: ['GET', 'OPTIONS'] },
  { re: /^\/api\/tickets\/[^/]+\/transition\/?$/, methods: ['POST', 'OPTIONS'] },
  { re: /^\/api\/tickets\/[^/]+\/status\/?$/, methods: ['PATCH', 'OPTIONS'] },
];

function matchKnownRoute(pathname) {
  for (const route of ROUTE_METHODS) {
    if (route.re.test(pathname)) return route;
  }
  return null;
}

/**
 * @param {object} deps
 * @param {ReturnType<import('./tickets.repo.js').createRepo>} deps.repo
 * @param {string} [deps.staticDir]
 * @param {string} [deps.corsOrigins]
 */
export function createApp({ repo, staticDir, corsOrigins }) {
  const app = express();
  app.disable('x-powered-by');

  app.use(requestIdMiddleware);
  app.use(createCorsMiddleware(corsOrigins));
  app.use(express.json({ limit: '1mb', type: ['application/json', 'application/*+json'] }));

  // 畸形百分号编码（/%、/%E0%A4%A、/api/tickets/%）会在路由参数解码阶段抛 URIError → 5xx。
  // 这属于客户端输入错误，统一提前拦截为 400，不污染 5xx 指标、不写 URIError 堆栈日志。
  app.use((req, _res, next) => {
    try {
      decodeURIComponent(req.originalUrl.split('?')[0] || '/');
      return next();
    } catch {
      return next(badRequest('path', '请求路径编码非法'));
    }
  });

  app.use('/api', createTicketRouter(repo));

  // /api 下未命中任何路由：已知路径 → 405；未知路径 → JSON 404（绝不回退 HTML）
  app.use('/api', (req, _res, next) => {
    const known = matchKnownRoute(req.originalUrl.split('?')[0]);
    if (known && !known.methods.includes(req.method)) return next(methodNotAllowed());
    return next(apiNotFound());
  });

  // 同源托管前端构建产物（非 /api）
  if (staticDir) {
    app.use(createStaticMiddleware(staticDir));
  }

  app.use(errorHandler);
  return app;
}
