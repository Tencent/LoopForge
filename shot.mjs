import { chromium } from '/var/lib/open-projects-node/workspaces/thr_441aa41aa8e0/lf/chatbot/node_modules/playwright/index.mjs';
const browser = await chromium.launch({ executablePath: '/usr/bin/chromium', args:['--no-sandbox'] });
const ctx = await browser.newContext({ locale:'zh-CN', viewport:{width:1440,height:900}, deviceScaleFactor:2 });
await ctx.addCookies([{name:'agentflow_user', value:process.env.CV, domain:'127.0.0.1', path:'/'}]);
const page = await ctx.newPage();
page.on('console', m => { if (m.type()==='error') console.log('CONSOLE', m.text().slice(0,160)); });
await page.goto('http://127.0.0.1:18090/', {waitUntil:'networkidle'});
await page.waitForTimeout(2500);
// real UI action: open the run modal for the project's published LOOP
await page.evaluate(() => openRunModal('p1-acceptance'));
await page.waitForTimeout(2500);
await page.screenshot({path:'/tmp/shot-modal.png'});
const state = await page.evaluate(() => ({disabled: document.querySelector('#confirmRun').disabled, readiness: document.querySelector('#runWorkflowReadiness').textContent.trim().slice(0,200)}));
console.log('modal', JSON.stringify(state));
if (state.disabled) { console.log('RUN BUTTON DISABLED - abort'); await browser.close(); process.exit(2); }
// 65,536-byte multi-line log pasted into the task input
const big = 'ERROR 2026-12-12 request failed\n'.repeat(2049).slice(0,65536);
await page.fill('#runInput', big);
console.log('input bytes', await page.evaluate(() => new TextEncoder().encode(document.querySelector('#runInput').value).length));
await page.click('#confirmRun');
await page.waitForTimeout(2500);
await page.screenshot({path:'/tmp/shot-error.png'});
const toastText = await page.evaluate(() => [...document.querySelectorAll('.toast,.hui-toast,[role=status]')].map(e=>e.textContent.trim()).join(' | '));
console.log('toast', JSON.stringify(toastText));
await browser.close();
