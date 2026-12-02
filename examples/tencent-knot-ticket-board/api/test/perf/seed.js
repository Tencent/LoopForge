'use strict';

// 造数脚本：node test/perf/seed.js [count]（默认 10000）
// 使用与 API 相同的环境变量（DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME）。
const { loadConfig } = require('../../src/config');
const db = require('../../src/db');

async function main() {
  const count = Number(process.argv[2] || 10000);
  if (!Number.isSafeInteger(count) || count < 1) throw new Error('invalid count');

  const config = loadConfig();
  db.createPool(config.db);
  await db.bootstrap();

  const priorities = ['低', '中', '高'];
  const statuses = ['待处理', '处理中', '已解决'];
  const pool = db.getPool();
  const BATCH = 500;
  for (let offset = 0; offset < count; offset += BATCH) {
    const size = Math.min(BATCH, count - offset);
    const values = [];
    const placeholders = [];
    for (let i = 0; i < size; i += 1) {
      const n = offset + i;
      placeholders.push('(?, ?, ?, ?, ?)');
      values.push(
        `工单标题-${n}`,
        `演示描述-${n}`,
        priorities[n % 3],
        statuses[n % 3],
        `客服-${n % 20}`
      );
    }
    await pool.execute(
      `INSERT INTO tickets (title, description, priority, status, submitter) VALUES ${placeholders.join(',')}`,
      values
    );
  }
  const [rows] = await pool.execute('SELECT COUNT(*) AS total FROM tickets');
  console.log(`seeded ${count} rows, table now has ${rows[0].total} rows`);
  await pool.end();
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
