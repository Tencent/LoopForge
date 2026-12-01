import {test,expect} from '@playwright/test';
import {signInUnconfigured,switchProject,openSettingsPage} from './helpers.mjs';

// Real platform auth, persistence and rendering. Only the account-dependent
// model catalog is a fixture: this suite never logs into a paid model or IM.
test.use({trace:'off',screenshot:'off'});
for(const viewport of [{width:1280,height:900},{width:390,height:844}]) {
 test(`channel Codex login picker saves and preserves model at ${viewport.width}px`,async({page},info)=>{
  await page.setViewportSize(viewport);
  let forbidden=false;const queries=[];
  await page.route('**/api/assistant/models?feature=bot&**',async route=>{
   queries.push(new URL(route.request().url()));
   await route.fulfill({status:forbidden?403:200,json:forbidden?{error:'无权访问项目'}:{engines:[{id:'codex',name:'Codex',personal:false,configured:true,runnerLogin:true}],models:[{id:'codex:fixture-model',name:'Fixture Model',engine:'codex'}]}});
  });
  await signInUnconfigured(page);await switchProject(page,'welcome');
  const name=`Channel runner acceptance ${viewport.width} ${Date.now()}`;
  const response=await page.request.post('/api/notification-bots',{data:{projectId:'welcome',name,channel:'wecom',botId:`fixture-${Date.now()}`,secret:'inert-browser-fixture',enabled:false,interactionEnabled:false,model:'codex:fixture-model',writeApproval:'readonly'}});
  expect(response.status()).toBe(200);const bot=await response.json();
  try {
   await openSettingsPage(page,'bots');
   await page.locator(`[data-bot-edit="${bot.id}"]`).click();
   const executor=page.locator('#botModelPicker [data-feature-executor]');
   const model=page.locator('#botModelPicker [data-feature-model]');
   await expect(executor).toBeEnabled();await expect(model).toBeEnabled();
   await expect(model).toHaveValue('codex:fixture-model');
   expect(queries.at(-1).searchParams.get('projectId')).toBe('welcome');
   await executor.focus();await page.keyboard.press('Tab');await expect(model).toBeFocused();
   const box=await model.boundingBox();expect(box.x).toBeGreaterThanOrEqual(0);expect(box.x+box.width).toBeLessThanOrEqual(viewport.width);
   await page.locator('#botForm input[name="name"]').fill(name+' saved');
   await page.locator('#botForm button[type="submit"]').click();
   await expect(page.locator('#botRefreshSessions')).toBeVisible();
   const saved=await page.request.get(`/api/notification-bots?projectId=welcome`).then(r=>r.json());
   expect(saved.find(item=>item.id===bot.id)).toMatchObject({name:name+' saved',model:'codex:fixture-model',enabled:false});
   await page.locator('#botsContent [data-bot-back]').first().click();
   forbidden=true;
   await page.locator(`[data-bot-edit="${bot.id}"]`).click();
   await expect(model).toHaveValue('codex:fixture-model');await expect(model).toBeDisabled();
   await expect(page.locator('#botModelPicker [data-feature-status]')).toContainText('模型列表加载失败');
   await page.evaluate(async()=>{
    await Promise.all(document.getAnimations().filter(animation=>animation.effect?.getTiming().iterations!==Infinity).map(animation=>animation.finished.catch(()=>{})));
   });
   const status=page.locator('#botModelPicker [data-feature-status]');
   await status.scrollIntoViewIfNeeded();
   await expect(status).toBeInViewport();
   await page.screenshot({path:info.outputPath(`channel-runner-${viewport.width}.png`),fullPage:true});
  } finally {
   expect((await page.request.delete(`/api/notification-bots/${bot.id}`)).ok()).toBe(true);
  }
 });
}
