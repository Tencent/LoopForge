// 进程入口：读 env → 幂等迁移（独立连接，库未创建也能跑）→ 建池 → 监听 → 优雅退出。
import { createApp } from './app.js';
import { createPool } from './db.js';
import { createRepo } from './tickets.repo.js';
import { runMigrations } from '../scripts/migrate.js';

const PORT = Number(process.env.PORT || 8080);
// server/src/server.js → ../../frontend/dist（同源托管前端构建产物；修前写成 ../frontend/dist
// 指向不存在的 server/frontend/dist，导致默认 `npm start` 打开 http://127.0.0.1:8080/ 是 404）
const STATIC_DIR =
  process.env.STATIC_DIR || new URL('../../frontend/dist', import.meta.url).pathname;

async function main() {
  // 先建库建表：使用不带 database 的独立连接，保证首次部署时库不存在也能成功
  if (String(process.env.AUTO_MIGRATE || 'true') === 'true') {
    await runMigrations();
    console.log('[startup] schema ensured (idempotent)');
  }

  const pool = createPool();
  const app = createApp({
    repo: createRepo(pool),
    staticDir: STATIC_DIR,
    corsOrigins: process.env.CORS_ALLOWED_ORIGINS,
  });

  const server = app.listen(PORT, () => {
    console.log(`[startup] listening on http://127.0.0.1:${PORT} (static: ${STATIC_DIR})`);
  });

  const shutdown = async (signal) => {
    console.log(`[shutdown] ${signal} received`);
    server.close(async () => {
      await pool.end().catch(() => {});
      process.exit(0);
    });
  };
  process.on('SIGTERM', () => shutdown('SIGTERM'));
  process.on('SIGINT', () => shutdown('SIGINT'));
}

main().catch((err) => {
  console.error('[startup] failed:', err.message);
  process.exit(1);
});
