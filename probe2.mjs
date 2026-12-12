import { chromium } from '/var/lib/open-projects-node/workspaces/thr_441aa41aa8e0/lf/chatbot/node_modules/playwright/index.mjs';
const cookieVal = process.env.CV;
const browser = await chromium.launch({ executablePath: '/usr/bin/chromium', args:['--no-sandbox'] });
const ctx = await browser.newContext({ locale:'zh-CN', viewport:{width:1440,height:900} });
await ctx.addCookies([{name:'agentflow_user', value:cookieVal, domain:'127.0.0.1', path:'/'}]);
const page = await ctx.newPage();
await page.goto('http://127.0.0.1:18090/', {waitUntil:'networkidle', timeout:60000});
await page.waitForTimeout(1500);
// open project picker
await page.getByText('选择项目', {exact:false}).first().click();
await page.waitForTimeout(800);
await page.screenshot({path:'/tmp/ui-proj.png'});
const body = await page.evaluate(() => document.body.innerText);
console.log('TEXT:', body.slice(0,1200));
await browser.close();