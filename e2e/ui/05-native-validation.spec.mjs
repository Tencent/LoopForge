// 中文界面的表单校验：浏览器原生校验气泡跟随浏览器语言，中文界面里也必须是中文。
// 访问密钥的创建表单是一个真实的 required 输入框，空白提交即可复现。
// 登录页（login.html）不加载 app.js，但同样加载 native-validation.js，两处都要覆盖。
import { test, expect, watchErrors, openView } from './fixtures.mjs';
import { cfg } from '../lib/env.mjs';

test.describe('native form validation follows the interface language', () => {
  test('a Chinese page explains a missing required field in Chinese', async ({ page }) => {
    const errors = watchErrors(page);
    await page.addInitScript(() => localStorage.setItem('loopforge.lang', 'zh'));
    await openView(page, 'guide');
    const name = page.locator('#accessTokenForm input[name="name"]');
    await expect(name).toBeVisible();
    await page.locator('#accessTokenForm button[type="submit"]').click();
    await expect(name).toHaveJSProperty('validationMessage', '请填写此项');
    const notice = page.locator('#validationNotice');
    await expect(notice).toBeVisible();
    await expect(notice).toHaveText('请填写此项');
    // 填入内容后提示收起，提交可以继续。
    await name.fill('e2e validation probe');
    await expect(notice).toBeHidden();

    await name.evaluate(input => input.setCustomValidity('请使用其他密钥名称'));
    await page.locator('#accessTokenForm button[type="submit"]').click();
    await expect(name).toHaveJSProperty('validationMessage', '请使用其他密钥名称');
    await expect(notice).toHaveText('请使用其他密钥名称');
    await expect(notice).toBeVisible();
    expect(errors).toEqual([]);
  });

  test('an English page keeps the browser’s own message', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('loopforge.lang', 'en'));
    await openView(page, 'guide');
    const name = page.locator('#accessTokenForm input[name="name"]');
    await expect(name).toBeVisible();
    await page.locator('#accessTokenForm button[type="submit"]').click();
    await expect(name).toHaveJSProperty('validationMessage', 'Please fill out this field.');
    await expect(page.locator('#validationNotice')).toBeHidden();
  });

  // 按Enter 的隐式提交不走 click、submit 又只在通过校验后派发：
  // 中文界面必须靠 invalid 事件压掉原生气泡并给出中文提示。
  test('pressing Enter in a Chinese form still explains the error in Chinese', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('loopforge.lang', 'zh'));
    await openView(page, 'guide');
    const name = page.locator('#accessTokenForm input[name="name"]');
    await expect(name).toBeVisible();
    await name.focus();
    await page.keyboard.press('Enter');
    const notice = page.locator('#validationNotice');
    await expect(notice).toBeVisible();
    await expect(notice).toHaveText('请填写此项');
    await expect(name).toHaveJSProperty('validationMessage', '请填写此项');
    await expect(name).toBeFocused();
    // 提示还在显示的 3 秒内切换界面语言：lfSetLang 派发 loopforge:lang-leave，提示同步收起后整页重载。
    const hidOnLangLeave = await page.evaluate(() => {
      const visible = !document.getElementById('validationNotice').hidden;
      window.lfSetLang('en');
      return visible && document.getElementById('validationNotice').hidden;
    });
    expect(hidOnLangLeave).toBe(true);
    await expect(page.locator('html')).toHaveAttribute('data-lang', 'en');
    await expect(page.locator('#validationNotice')).toBeHidden();
  });

  // 没有提交按钮的单字段表单按 Enter 走隐式提交（invalid 事件路径，不经过 click）。
  test('pressing Enter in a single-field form without a submit button explains the error in Chinese', async ({ page }) => {
    await page.addInitScript(() => localStorage.setItem('loopforge.lang', 'zh'));
    await openView(page, 'guide');
    await page.evaluate(() => {
      const form = document.createElement('form');
      const input = document.createElement('input');
      input.name = 'probe'; input.required = true;
      form.appendChild(input);
      document.body.appendChild(form);
      input.focus();
    });
    const probe = page.locator('input[name="probe"]');
    await page.keyboard.press('Enter');
    const notice = page.locator('#validationNotice');
    await expect(notice).toBeVisible();
    await expect(notice).toHaveText('请填写此项');
    await expect(probe).toHaveJSProperty('validationMessage', '请填写此项');
    await expect(probe).toBeFocused();
    await page.evaluate(() => document.querySelector('input[name="probe"]')?.form?.remove());
  });

  // 登录页是独立页面（不加载 app.js）：同样要用中文接管原生校验。
  test('the Chinese login page explains a missing required field in Chinese', async ({ browser }) => {
    const context = await browser.newContext();
    const page = await context.newPage();
    const errors = watchErrors(page);
    await page.addInitScript(() => localStorage.setItem('loopforge.lang', 'zh'));
    await page.goto(`${cfg.base}/login.html`);
    const login = page.locator('#loginForm input[name="login"]');
    await expect(login).toBeVisible();
    await page.locator('#loginSubmit').click();
    await expect(login).toHaveJSProperty('validationMessage', '请填写此项');
    const notice = page.locator('#validationNotice');
    await expect(notice).toBeVisible();
    await expect(notice).toHaveText('请填写此项');
    // 填入内容后提示收起。
    await login.fill('e2e-validation-probe');
    await expect(notice).toBeHidden();
    expect(errors).toEqual([]);
    await context.close();
  });

  test('the English login page keeps the browser’s own message', async ({ browser }) => {
    const context = await browser.newContext();
    const page = await context.newPage();
    await page.addInitScript(() => localStorage.setItem('loopforge.lang', 'en'));
    await page.goto(`${cfg.base}/login.html`);
    const login = page.locator('#loginForm input[name="login"]');
    await expect(login).toBeVisible();
    await page.locator('#loginSubmit').click();
    await expect(login).toHaveJSProperty('validationMessage', 'Please fill out this field.');
    await expect(page.locator('#validationNotice')).toBeHidden();
    await context.close();
  });
});