import { chromium } from '/var/lib/open-projects-node/workspaces/thr_441aa41aa8e0/lf/chatbot/node_modules/playwright/index.mjs';
const browser = await chromium.launch({ executablePath: '/usr/bin/chromium', args:['--no-sandbox'] });
const ctx = await browser.newContext({ locale:'zh-CN', viewport:{width:1440,height:900} });
await ctx.addCookies([{name:'agentflow_user', value:process.env.CV, domain:'127.0.0.1', path:'/'}]);
const page = await ctx.newPage();
await page.goto('http://127.0.0.1:18090/', {waitUntil:'networkidle'});
await page.waitForTimeout(1200);
await page.locator('[data-view="issues"]').first().click();
await page.waitForTimeout(2000);
const btns = await page.evaluate(()=>[...document.querySelectorAll('button')].filter(e=>e.offsetParent).map((e,i)=>`${i}: ${e.id||''} ${(e.getAttribute('aria-label')||e.innerText||'').trim().slice(0,30)}`));
console.log(btns.filter(s=>s.includes('需求')||s.includes('新建')).join('\n'));
const b = page.locator('#dashNewRequirement');
console.log('visible', await b.isVisible());
if (await b.isVisible()) { await b.click(); } else { await page.getByRole('button',{name:/新建需求/}).first().click({force:true}); }
await page.waitForTimeout(1200);
await page.screenshot({path:'/tmp/ui-newissue.png'});
const els = await page.evaluate(()=>[...document.querySelectorAll('input,textarea,button')].filter(e=>e.offsetParent).map((e,i)=>`${i}: <${e.tagName}> name=${e.name||''} ph=${e.placeholder||''} id=${e.id||''} text=${(e.innerText||'').trim().slice(0,20)}`));
console.log(els.join('\n'));
await browser.close();
