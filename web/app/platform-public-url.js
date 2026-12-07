const platformPublicURLEndpoint = '/api/platform/public-url';

// 平台管理 → 外部访问地址。这个地址会被平台写进发到站外的链接里：IM 的账号
// 绑定链接、写操作确认链接，以及通知里的运行详情链接。没有它，Bot 只能回复
// 「生成不了绑定链接」。
//
// 「填入当前访问地址」取的是浏览器自己的 location.origin，不读也不信任服务端
// 的 Host 头：这个值会被拼进带一次性 token 的绑定链接，可被伪造就是钓鱼面。
function platformPublicURLHTML() {
  return `
    <section class="platform-admin-main-card" id="platformPublicURLCard">
      <div class="platform-admin-head">
        <div class="platform-admin-head-meta">
          <h2>${lfT('平台外部访问地址', 'Platform public address', "Địa chỉ truy cập bên ngoài của nền tảng")}</h2>
          <p>${lfT(
            '用户打开平台用的地址。平台会把它写进发到站外的链接：IM 账号绑定链接、写操作确认链接，以及通知里的运行详情链接。',
            'The address users open this platform on. It goes into the links the platform sends elsewhere: chat account binding, write confirmation, and the run detail link in notifications.', "Địa chỉ người dùng dùng để mở nền tảng. Địa chỉ này được đưa vào liên kết gửi ra ngoài: liên kết tài khoản IM, xác nhận thao tác ghi và chi tiết lượt chạy trong thông báo.",
          )}</p>
        </div>
      </div>
      <div class="platform-admin-row" data-public-url-current>
        <div class="platform-admin-info" data-i18n-skip></div>
      </div>
      <form class="platform-shared-key-form" autocomplete="off">
        <label class="platform-field">
          <span>${lfT('访问地址', 'Public address', "Địa chỉ truy cập")}</span>
          <input name="value" type="url" placeholder="https://loopforge.example.com" maxlength="512" spellcheck="false" autocapitalize="off" required>
          <small class="platform-field-hint">${lfT(
            '只填到主机和端口，例如 https://loopforge.example.com 或 http://203.0.113.10:8090。必须是用户手机上的 IM 能打开的地址。',
            'Host and port only, e.g. https://loopforge.example.com or http://203.0.113.10:8090. It must be reachable from the phone that opens the chat link.', "Chỉ nhập máy chủ và cổng, ví dụ https://loopforge.example.com hoặc http://203.0.113.10:8090. Địa chỉ phải truy cập được từ ứng dụng IM trên điện thoại của người dùng.",
          )}</small>
        </label>
        <div class="platform-shared-key-actions">
          <button type="button" class="button ghost" data-public-url-fill>${lfT('填入当前访问地址', 'Use the address I opened', "Dùng địa chỉ đang truy cập")}</button>
          <button type="button" class="button ghost danger" data-public-url-clear hidden>${lfT('清除', 'Clear', 'Xóa')}</button>
          <button type="submit" class="button primary">${lfT('保存', 'Save', 'Lưu')}</button>
        </div>
      </form>
    </section>`;
}

async function loadPlatformPublicURL(host) {
  const card = host.querySelector('#platformPublicURLCard');
  if (!card) return;
  const form = card.querySelector('form');
  const field = form.elements.namedItem('value');
  const current = card.querySelector('[data-public-url-current] .platform-admin-info');
  const fill = card.querySelector('[data-public-url-fill]');
  const clear = card.querySelector('[data-public-url-clear]');
  const save = form.querySelector('button[type="submit"]');
  let busy = false;

  function sourceBadge(view) {
    if (view.source === 'settings') return `<span class="platform-source-badge source-default">${lfT('平台设置', 'Platform setting', "Cài đặt nền tảng")}</span>`;
    if (view.source === 'env') return `<span class="platform-source-badge source-env">${lfT('环境变量', 'Environment', 'Biến môi trường')}</span>`;
    return `<span class="platform-source-badge source-builtin">${lfT('未配置', 'Not configured', 'Chưa cấu hình')}</span>`;
  }

  function render(view) {
    const lines = [`<strong>${view.value ? escapeHTML(view.value) : lfT('未配置，IM 绑定链接和确认链接都生成不了', 'Not configured: chat binding and confirmation links cannot be built', "Chưa cấu hình: không thể tạo liên kết tài khoản IM và liên kết xác nhận")}</strong>`, sourceBadge(view)];
    // 页面设置优先于环境变量，所以被盖掉的那个要讲清楚，不然运维会以为改了没生效。
    if (view.source === 'settings' && view.envValue && view.envValue !== view.value) {
      lines.push(`<small>${lfT('环境变量 AGENTFLOW_PUBLIC_URL 当前是', 'AGENTFLOW_PUBLIC_URL is currently', "Biến môi trường AGENTFLOW_PUBLIC_URL hiện là")} <code>${escapeHTML(view.envValue)}</code>${lfT('，已被这里的设置覆盖。', ', overridden by this setting.', ", đã bị cấu hình này ghi đè.")}</small>`);
    }
    if (view.source === 'env') {
      lines.push(`<small>${lfT('来自部署时的环境变量；在这里保存会覆盖它。', 'From the deployment environment; saving here overrides it.', "Lấy từ biến môi trường triển khai; lưu tại đây sẽ ghi đè giá trị đó.")}</small>`);
    }
    const warningText = view.warning ? (window.lfServerErrorText?.(view.warning) ?? view.warning) : '';
    if (warningText) lines.push(`<small class="bot-record-error">${escapeHTML(warningText)}</small>`);
    if (view.updatedBy) lines.push(`<small>${lfT('最后修改', 'Last changed by', "Sửa lần cuối bởi")}：${escapeHTML(view.updatedBy)}${view.updatedAt ? ` · ${escapeHTML(new Date(view.updatedAt).toLocaleString())}` : ''}</small>`);
    current.innerHTML = lines.join('');
    field.value = view.stored || '';
    field.placeholder = view.envValue || 'https://loopforge.example.com';
    clear.hidden = !view.stored;
  }

  async function change(action) {
    if (busy) return;
    busy = true;
    [save, clear, fill].forEach(button => { button.disabled = true; });
    try {
      render(await action());
    } catch (error) {
      toast(window.lfServerErrorText?.(error.message) ?? error.message, 'err');
    } finally {
      [save, clear, fill].forEach(button => { button.disabled = false; });
      busy = false;
    }
  }

  fill.onclick = () => { field.value = location.origin; field.focus(); };
  form.onsubmit = event => {
    event.preventDefault();
    change(async () => {
      const view = await api(platformPublicURLEndpoint, {method: 'PUT', body: JSON.stringify({value: field.value.trim()})});
      const warningText = view.warning ? (window.lfServerErrorText?.(view.warning) ?? view.warning) : '';
      toast(warningText || lfT('外部访问地址已保存', 'Public address saved', "Đã lưu địa chỉ truy cập"), warningText ? 'err' : 'ok');
      return view;
    });
  };
  clear.onclick = async () => {
    if (busy || !await afConfirm({
      title: lfT('清除外部访问地址', 'Clear public address', "Xóa địa chỉ truy cập"),
      message: lfT(
        '清除后将使用部署环境变量中的地址。如果环境变量未配置，平台将无法生成 IM 绑定和确认链接。',
        'Clearing the setting uses the deployment environment address. If it is unset, the platform cannot generate chat binding or confirmation links.', "Sau khi xóa, nền tảng sẽ dùng địa chỉ từ biến môi trường triển khai. Nếu chưa cấu hình, không thể tạo liên kết IM và xác nhận.",
      ),
      confirmText: lfT('清除', 'Clear', 'Xóa'),
      danger: true,
    }) || !card.isConnected || clear.hidden) return;
    return change(async () => {
      const view = await api(platformPublicURLEndpoint, {method: 'DELETE'});
      toast(view.source === 'env'
        ? lfT('已清除，改回使用环境变量', 'Cleared. The environment address now applies', "Đã xóa. Đang dùng địa chỉ từ biến môi trường")
        : lfT('已清除，外部访问地址未配置', 'Cleared. No public address is configured', "Đã xóa. Chưa cấu hình địa chỉ truy cập"), 'ok');
      return view;
    });
  };

  try {
    render(await api(platformPublicURLEndpoint, {silent: true}));
  } catch (error) {
    current.innerHTML = `<small class="bot-record-error">${escapeHTML(window.lfServerErrorText?.(error.message) ?? error.message)}</small>`;
  }
}
