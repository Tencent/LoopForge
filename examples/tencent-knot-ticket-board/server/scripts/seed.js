// 灌入虚构演示数据（性能测算用）。默认 10000 行，全部为虚构内容。
// 用法：node scripts/seed.js --count 10000 [--clear]
import { createPool } from '../src/db.js';
import { runMigrations } from './migrate.js';

const args = process.argv.slice(2);
const getArg = (name, fallback) => {
  const i = args.indexOf(`--${name}`);
  return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
};

const COUNT = Number(getArg('count', 10000));
const CLEAR = args.includes('--clear');

const TITLES = [
  '打印机无法连接',
  'VPN 登录失败',
  '邮箱收不到外部邮件',
  '会议室投影无信号',
  '笔记本电池异常掉电',
  '共享盘权限申请',
  '门禁卡无法刷开',
  '系统导出报表超时',
  '账号密码重置申请',
  '客户端频繁闪退',
];
const DESCRIPTIONS = [
  '3 楼会议室打印机离线，重启后仍显示脱机。',
  '输入工号和密码后提示认证失败，其他同事可正常登录。',
  '外部客户邮件延迟超过 30 分钟，内部邮件正常。',
  'HDMI 接入后投影仪无画面，已更换线材。',
  '满电状态下 30 分钟内掉到 20%，影响外出办公。',
  '需要访问部门共享盘的只读权限，用于月度报表核对。',
  '新补办的门禁卡在 2 号门无响应。',
  '导出近三个月明细时页面卡住，最终超时。',
  '忘记密码，需重置并绑定新手机号。',
  '打开工单模块后点击筛选即闪退，重装无效。',
];
const SUBMITTERS = ['客服一组', '客服二组', '客服三组', '运维值班', '主管办'];
const PRIORITIES = ['低', '中', '高'];
const STATUSES = ['待处理', '处理中', '已解决'];

async function main() {
  const pool = createPool();
  try {
    await runMigrations(pool);
    if (CLEAR) {
      await pool.query('DELETE FROM tickets');
      console.log('[seed] cleared existing rows');
    }

    const batch = 500;
    let inserted = 0;
    while (inserted < COUNT) {
      const size = Math.min(batch, COUNT - inserted);
      const values = [];
      const params = [];
      for (let i = 0; i < size; i += 1) {
        values.push('(?, ?, ?, ?, ?)');
        params.push(
          `${TITLES[i % TITLES.length]}-${inserted + i + 1}`,
          DESCRIPTIONS[i % DESCRIPTIONS.length],
          PRIORITIES[(inserted + i) % PRIORITIES.length],
          STATUSES[(inserted + i) % STATUSES.length],
          SUBMITTERS[(inserted + i) % SUBMITTERS.length],
        );
      }
      // eslint-disable-next-line no-await-in-loop
      await pool.query(
        `INSERT INTO tickets (title, description, priority, status, submitter) VALUES ${values.join(',')}`,
        params,
      );
      inserted += size;
    }

    const [rows] = await pool.query('SELECT COUNT(*) AS total FROM tickets');
    console.log(`[seed] inserted ${INSERTED_LABEL}, total rows = ${rows[0].total}`);
  } finally {
    await pool.end();
  }
}

const INSERTED_LABEL = COUNT;

main().catch((err) => {
  console.error('[seed] failed:', err.message);
  process.exit(1);
});
