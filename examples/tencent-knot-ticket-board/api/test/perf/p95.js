'use strict';

// 精确 P95 测量：固定并发数持续打点，记录每次请求延迟并计算 P95。
// 用法：node test/perf/p95.js [url] [concurrency] [durationMs]
// 默认：http://127.0.0.1:3000/api/tickets?page=1&pageSize=20  50 并发 30000ms
const http = require('node:http');

const url = process.argv[2] || 'http://127.0.0.1:3000/api/tickets?page=1&pageSize=20';
const concurrency = Number(process.argv[3] || 50);
const durationMs = Number(process.argv[4] || 30000);

const latencies = [];
const errors = [];
const deadline = Date.now() + durationMs;

function once() {
  return new Promise((resolve) => {
    const start = process.hrtime.bigint();
    const req = http.get(url, (res) => {
      res.resume();
      res.on('end', () => {
        const ms = Number(process.hrtime.bigint() - start) / 1e6;
        latencies.push(ms);
        if (res.statusCode !== 200) errors.push(res.statusCode);
        resolve();
      });
    });
    req.on('error', (e) => {
      errors.push(e.code || 'ERROR');
      resolve();
    });
  });
}

async function worker() {
  while (Date.now() < deadline) {
    await once();
  }
}

async function main() {
  const workers = Array.from({ length: concurrency }, () => worker());
  await Promise.all(workers);

  latencies.sort((a, b) => a - b);
  const percentile = (p) => {
    if (latencies.length === 0) return NaN;
    const idx = Math.min(latencies.length - 1, Math.ceil((p / 100) * latencies.length) - 1);
    return latencies[idx];
  };
  const round = (n) => Math.round(n * 100) / 100;

  console.log('=== 精确 P95 测量（真实 HTTP 请求）===');
  console.log(`url=${url}`);
  console.log(`concurrency=${concurrency} duration=${durationMs}ms total=${latencies.length} errors=${errors.length}`);
  console.log(`p50=${round(percentile(50))}ms p90=${round(percentile(90))}ms p95=${round(percentile(95))}ms p99=${round(percentile(99))}ms max=${round(latencies[latencies.length - 1])}ms`);
  console.log(`P95 <= 200ms ? ${percentile(95) <= 200 ? 'PASS' : 'FAIL'}`);
}

main().catch((e) => {
  console.error(e);
  process.exit(1);
});
