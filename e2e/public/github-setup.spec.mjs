import {test,expect} from '@playwright/test';
import {password,appReady} from './helpers.mjs';

test.use({trace:'off',screenshot:'off'});

test('GitHub authorization has a separate manual token path',async({page},info)=>{
  const errors=[],failed=[];
  page.on('pageerror',error=>errors.push(error.message));
  page.on('response',response=>{if(response.status()>=500)failed.push(response.status()+' '+response.url())});
  await page.goto('/login.html');
  await page.locator('[name="login"]').fill(process.env.LOOPFORGE_TEST_USER||'admin');
  await page.locator('[name="password"]').fill(password());
  await page.locator('#loginSubmit').click();
  await appReady(page);
  await page.waitForLoadState('networkidle');
  const capability=await page.request.get('/api/auth/github').then(response=>response.json());
  await page.goto('/#/settings');
  await expect(page.locator('#personalSettingsContent > .personal-settings-card')).toHaveCount(0);
  const panel=page.locator('#credentialPanel');
  await expect(panel).toBeVisible();
  const add=panel.getByRole('button',{name:'新增 Git 配置',exact:true});
  const chooser=await add.isVisible();
  const row=panel.locator('[data-credential-row="gitToken"]');
  if(chooser)await expect(row).toHaveCount(0);
  else await expect(row).toContainText('GitHub');
  await page.screenshot({path:info.outputPath('github-settings.png'),fullPage:true});
  if(chooser){
    await add.click();
    await page.getByRole('listbox',{name:'新增 Git 配置',exact:true}).getByRole('option',{name:'GitHub',exact:true}).click();
  }else await row.locator('[data-credential-act="setup"]').click();
  const wizard=page.locator('#credentialWizard');
  if(capability.enabled){
    await expect(wizard.locator('[data-github-start]')).toBeVisible();
    await expect(wizard.locator('[data-github-start]')).toBeEnabled();
  }else{
    await expect(wizard.locator('[data-github-start]')).toBeHidden();
    await expect(wizard).toContainText('已停用');
  }
  await expect(wizard.locator('input[name="secret"]')).toHaveCount(0);
  await expect(wizard.locator('.github-admin,[data-github-client]')).toHaveCount(0);
  await expect(wizard).not.toContainText('Client ID');
  await page.screenshot({path:info.outputPath('github-authorization.png'),fullPage:true});
  await wizard.getByRole('tab',{name:'访问令牌'}).click();
  await expect(wizard.locator('input[name="secret"]')).toBeVisible();
  await expect(wizard.locator('[data-github-connect]')).toHaveCount(0);
  await page.screenshot({path:info.outputPath('github-manual.png'),fullPage:true});
  await page.setViewportSize({width:390,height:844});
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  await expect(wizard.locator('.credential-dialog')).toBeInViewport();
  await page.screenshot({path:info.outputPath('github-mobile.png'),fullPage:true});
  expect(errors).toEqual([]);
  expect(failed).toEqual([]);
});

test('the GitHub OAuth entry points fail soft when the deployment has no OAuth app',async({page})=>{
  const errors=[];
  page.on('pageerror',error=>errors.push(error.message));
  // Both entry points redirect back to the login page instead of a 500, so a
  // user cannot get stuck on a broken redirect and the banner explains why.
  const start=await page.request.get('/api/auth/github/login/start',{maxRedirects:0});
  expect(start.status()).toBe(302);
  expect(new URL(start.headers()['location'],page.url()).searchParams.get('github_error')).toBe('unavailable');
  await page.goto('/api/auth/github/login/start');
  await expect(page).toHaveURL(/login\.html/);
  await expect(page.locator('#loginError')).toContainText(/GitHub 登录未启用|GitHub sign-in is not enabled/);

  const callback=await page.request.get('/api/auth/github/login/callback?error=access_denied',{maxRedirects:0});
  expect(callback.status()).toBe(302);
  expect(new URL(callback.headers()['location'],page.url()).searchParams.get('github_error')).toBe('unavailable');
  await page.goto('/api/auth/github/login/callback?error=access_denied');
  await expect(page).toHaveURL(/login\.html/);
  await expect(page.locator('#loginError')).toContainText(/GitHub 登录未启用|GitHub sign-in is not enabled/);
  expect(errors).toEqual([]);
});
