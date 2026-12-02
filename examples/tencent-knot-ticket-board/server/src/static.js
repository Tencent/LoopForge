// 同源静态托管 + SPA 回退。
// 关键约束（契约 §7）：/api/** 未定义路由必须返回 JSON 404，绝不回退成 index.html。
import fs from 'node:fs';
import path from 'node:path';
import { badRequest } from './errors.js';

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

    let urlPath;
    try {
      // 畸形百分号编码（/%、/%E0%A4%A、/%zz）属于客户端输入错误 → 400，不得落到 500
      urlPath = decodeURIComponent((req.path || '/').split('?')[0]);
    } catch {
      return next(badRequest('path', '请求路径编码非法'));
    }
    // NUL 字节可直接截断底层路径解析，一律拒绝
    if (urlPath.includes('\u0000')) return next(badRequest('path', '请求路径非法'));

    const candidate = path.normalize(path.join(root, urlPath));
    // 目录穿越防护：用相对路径判定，避免 root 同前缀兄弟目录（dist-backup 等）被读取
    const rel = path.relative(root, candidate);
    const outside = rel === '..' || rel.startsWith(`..${path.sep}`) || path.isAbsolute(rel);
    if (outside) return next();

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
