// 中文界面的表单校验：浏览器原生校验气泡跟随浏览器语言，中文界面里也必须是中文。
// 访问密钥的创建表单是一个真实的 required 输入框，空白提交即可复现。
import { test, expect, watchErrors, openView } from './fixtures.mjs';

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
});