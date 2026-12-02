// 列表接口压力测试：默认 50 并发、持续 20 秒，统计 P50/P95/P99（契约 B15）。
// 默认压 GET /api/tickets?status=待处理&page=1&pageSize=20；--page 可验证深分页（F-01）。
// 用法：node scripts/loadtest.js [--base http://127.0.0.1:8080] [--concurrency 50] [--duration 20] [--page 1] [--pageSize 20]
const args = process.argv.slice(2);
const getArg = (name, fallback) => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
};

const BASE = getArg('base', 'http://127.0.0.1:8080');
const CONCURRENCY = Number(getArg('concurrency', 50));
const DURATION = Number(getArg('duration', 20));
const PAGE = getArg('page', 1); // 深分页用例：--page 99999
const PAGE_SIZE = getArg('pageSize', 20);
const URL_UNDER_TEST =
  `${BASE}/api/tickets?status=${encodeURIComponent('待处理')}` +
  `&page=${PAGE}&pageSize=${PAGE_SIZE}`;

function percentile(sorted, p) {
  if (!sorted.length) return 0;
  const idx = Math.min(sorted.length - 1, Math.ceil((p / 100) * sorted.length) - 1);
  return sorted[idx];
}

async function main() {
  const latencies = [];
  const statuses = new Map();
  let errors = 0;
  const deadline = Date.now() + DURATION * 1000;

  async function worker() {
    while (Date.now() < deadline) {
      const started = process.hrtime.bigint();
      try {
        // eslint-disable-next-line no-await-in-loop
        const res = await fetch(URL_UNDER_TEST);
        // eslint-disable-next-line no-await-in-loop
        await res.arrayBuffer();
        const elapsed = Number(process.hrtime.bigint() - started) / 1e6;
        latencies.push(elapsed);
        statuses.set(res.status, (statuses.get(res.status) || 0) + 1);
      } catch {
        errors += 1;
      }
    }
  }

  console.log(`[loadtest] target=${URL_UNDER_TEST}`);
  console.log(`[loadtest] concurrency=${CONCURRENCY} duration=${DURATION}s page=${PAGE} pageSize=${PAGE_SIZE}`);
  await Promise.all(Array.from({ length: CONCURRENCY }, () => worker()));

  latencies.sort((a, b) => a - b);
  const sum = latencies.reduce((acc, v) => acc + v, 0);
  const report = {
    requests: latencies.length,
    errors,
    statusCodes: Object.fromEntries(statuses),
    avgMs: Number((sum / (latencies.length || 1)).toFixed(2)),
    p50Ms: Number(percentile(latencies, 50).toFixed(2)),
    p95Ms: Number(percentile(latencies, 95).toFixed(2)),
    p99Ms: Number(percentile(latencies, 99).toFixed(2)),
    maxMs: Number((latencies[latencies.length - 1] || 0).toFixed(2)),
    concurrency: CONCURRENCY,
    durationSec: DURATION,
    page: Number(PAGE),
    pageSize: Number(PAGE_SIZE),
  };
  console.log('[loadtest] result:', JSON.stringify(report));
  if (report.p95Ms > 200) {
    console.error('[loadtest] FAIL p95 > 200ms');
    process.exit(2);
  }
}

main().catch((err) => {
  console.error('[loadtest] failed:', err.message);
  process.exit(1);
});
