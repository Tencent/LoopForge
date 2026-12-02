// 执行幂等 DDL。可被 server.js 启动时调用，也可单独 `node scripts/migrate.js`。
import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import mysql from 'mysql2/promise';
import { readDbConfig } from '../src/db.js';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const SCHEMA_PATH = path.join(HERE, '..', 'db', 'schema.sql');

/** 读取 schema.sql，并把库名替换为目标库名（默认 knot_ticket）。 */
export async function loadSchemaSql(dbName = 'knot_ticket') {
  const raw = await fs.readFile(SCHEMA_PATH, 'utf8');
  return raw.replaceAll('`knot_ticket`', `\`${dbName}\``);
}

/** 按语句拆分 DDL（去掉 `--` 行注释），便于在未开启 multipleStatements 的连接池上顺序执行。 */
export function splitStatements(sql) {
  return sql
    .split('\n')
    .filter((line) => !line.trim().startsWith('--'))
    .join('\n')
    .split(';')
    .map((stmt) => stmt.trim())
    .filter(Boolean);
}

/**
 * 幂等迁移：CREATE DATABASE/TABLE IF NOT EXISTS，重复执行不报错、不丢数据。
 * @param {import('mysql2/promise').Pool} [pool]
 */
export async function runMigrations(pool) {
  const cfg = readDbConfig();
  const sql = await loadSchemaSql(cfg.database);

  if (pool) {
    const conn = await pool.getConnection();
    try {
      // 连接池默认不开 multipleStatements，逐条顺序执行（CREATE DATABASE → USE → CREATE TABLE）
      for (const stmt of splitStatements(sql)) {
        // eslint-disable-next-line no-await-in-loop
        await conn.query(stmt);
      }
    } finally {
      conn.release();
    }
    return;
  }

  const conn = await mysql.createConnection({
    host: cfg.host,
    socketPath: cfg.socketPath,
    port: cfg.port,
    user: cfg.user,
    password: cfg.password,
    multipleStatements: true,
    charset: 'utf8mb4',
  });
  try {
    await conn.query(sql);
  } finally {
    await conn.end();
  }
}

if (process.argv[1] && process.argv[1].endsWith('migrate.js')) {
  runMigrations()
    .then(() => {
      const cfg = readDbConfig();
      console.log(`[migrate] ok -> ${cfg.user}@${cfg.host}:${cfg.port}/${cfg.database}`);
    })
    .catch((err) => {
      console.error('[migrate] failed:', err.message);
      process.exit(1);
    });
}
