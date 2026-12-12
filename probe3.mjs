import { chromium } from '/var/lib/open-projects-node/workspaces/thr_441aa41aa8e0/lf/chatbot/node_modules/playwright/index.mjs';
const browser = await chromium.launch({ executablePath: '/usr/bin/chromium', args:['--no-sandbox'] });
const ctx = await browser.newContext({ locale:'zh-CN' });
await ctx.addCookies([{name:'agentflow_user', value:process.env.CV, domain:'127.0.0.1', path:'/'}]);
const page = await ctx.newPage();
await page.goto('http://127.0.0.1:18090/', {waitUntil:'networkidle'});
await page.waitForTimeout(2000);
console.log('URL', page.url());
console.log('FRAMES', page.frames().map(f=>f.url()));
for (const f of page.frames()) {
  const t = await f.evaluate(()=>document.body ? document.body.innerText : '(no body)').catch(e=>'ERR '+e.message);
  console.log('---- frame', f.url(), 'len', t.length, JSON.stringify(t.slice(0,400)));
}
await browser.close();
