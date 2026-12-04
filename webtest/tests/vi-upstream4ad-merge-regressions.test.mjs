import test from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';

const modelPicker=readFileSync(new URL('../../web/app/assistant-models.js', import.meta.url),'utf8');
const notifications=readFileSync(new URL('../../web/app/notification-editor.js', import.meta.url),'utf8');
const runners=readFileSync(new URL('../../web/app/runners.js', import.meta.url),'utf8');

test('upstream model-picker fallbacks contain explicit zh/en/vi locales',()=>{
  assert.match(modelPicker,/lfT\('暂无可用执行器',\s*'No executor available',\s*'Chưa có trình thực thi'\)/);
  assert.match(modelPicker,/lfT\('暂无可选模型',\s*'No models to choose',\s*'Chưa có mô hình để chọn'\)/);
  assert.doesNotMatch(modelPicker,/window\.lfLang\?\.\(\)==='vi'\?'Chưa có trình thực thi':'暂无可用执行器'/);
});
test('Bot/chat labels stay user-typed and are never translated as platform copy',()=>{
  assert.match(notifications,/function notificationBotLabel\(bot,showDisabled\)/);
  assert.match(notifications,/data-i18n-skip>\$\{notificationBotLabel\(b,true\)\}<\/option>/);
});
test('runner rename action is reachable from own runner card without losing Vietnamese badge',()=>{
  assert.match(runners,/data-runner-rename="\$\{escapeHTML\(r\.id\)\}"/);
  assert.match(runners, /runner-card-name-line.*\$\{rename\}/);
  assert.match(runners,/Mặc định dự án/);
});
