'use strict';

// 环境变量解析与默认值（design.md §1.6 / O-13）
function parsePort(value, fallback) {
  if (value === undefined || value === '') return fallback;
  const n = Number(value);
  if (!Number.isInteger(n) || n < 1 || n > 65535) {
    throw new Error(`invalid port value: ${value}`);
  }
  return n;
}

function loadConfig(env = process.env) {
  const config = {
    db: {
      host: env.DB_HOST || 'mysql',
      port: parsePort(env.DB_PORT, 3306),
      user: env.DB_USER || 'ticket',
      password: env.DB_PASSWORD === undefined ? '' : env.DB_PASSWORD,
      name: env.DB_NAME || 'ticket_board',
      connectionLimit: parsePort(env.DB_CONNECTION_LIMIT, 20),
    },
    app: {
      port: parsePort(env.APP_PORT, 3000),
    },
    cors: {
      allowedOrigin: env.CORS_ALLOWED_ORIGIN || '',
    },
  };
  return config;
}

module.exports = { loadConfig };
