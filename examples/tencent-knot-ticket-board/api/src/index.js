'use strict';

const { loadConfig } = require('./config');
const db = require('./db');
const { createApp } = require('./app');

async function main() {
  const config = loadConfig();
  db.createPool(config.db);
  await db.bootstrap(); // 幂等 DDL，每次启动都跑
  const app = createApp(config);
  const server = app.listen(config.app.port, () => {
    console.log(`[ticket-board-api] listening on 0.0.0.0:${config.app.port}`);
  });

  function shutdown() {
    server.close(async () => {
      const pool = db.getPool();
      if (pool) await pool.end();
      process.exit(0);
    });
  }
  process.on('SIGTERM', shutdown);
  process.on('SIGINT', shutdown);
}

main().catch((err) => {
  console.error('[fatal] startup failed:', err && err.stack ? err.stack : err);
  process.exit(1);
});
