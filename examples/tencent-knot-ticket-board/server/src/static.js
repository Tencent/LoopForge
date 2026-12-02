// 同源静态托管 + SPA 回退。
// 关键约束（契约 §7）：/api/** 未定义路由必须返回 JSON 404，绝不回退成 index.html。
import fs from 'node:fs';
import path from 'node:path';

const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.css': 'text/css; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.ico': 'image/x-icon',
  '.woff2': 'font/woff2',
  '.map': 'application/json; charset=utf-8',
};

/**
 * 返回一个针对非 /api 路径的静态文件中间件（含 SPA 回退）。
 * 目录不存在时安静跳过（未构建前端也能只跑 API）。
 */
export function createStaticMiddleware(staticDir) {
  const root = staticDir ? path.resolve(staticDir) : null;
  const indexFile = root ? path.join(root, 'index.html') : null;

  return function staticMiddleware(req, res, next) {
    if (req.method !== 'GET' && req.method !== 'HEAD') return next();
    if (!root || !fs.existsSync(root)) return next();

    const urlPath = decodeURIComponent((req.path || '/').split('?')[0]);
    const candidate = path.normalize(path.join(root, urlPath));
    // 目录穿越防护
    if (!candidate.startsWith(root)) return next();

    if (fs.existsSync(candidate) && fs.statSync(candidate).isFile()) {
      res.setHeader('Content-Type', MIME[path.extname(candidate).toLowerCase()] || 'application/octet-stream');
      return res.sendFile(candidate);
    }

    // SPA 回退：仅非 /api 路径
    if (!urlPath.startsWith('/api') && fs.existsSync(indexFile)) {
      res.setHeader('Content-Type', MIME['.html']);
      return res.sendFile(indexFile);
    }
    return next();
  };
}
