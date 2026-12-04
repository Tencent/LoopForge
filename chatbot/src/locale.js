// The chat iframe shares the platform's same-origin language preference.
// Translate explicit UI labels only; never mutate React-managed DOM or chat content.
export function chatLocale() {
  let lang = "vi";
  try {
    const cookie = (document.cookie || "").match(/(?:^|;\s*)loopforge_lang=(en|zh|vi)(?:;|$)/)?.[1];
    if (cookie) lang = cookie;
  } catch { /* A restricted cookie must not block an explicit saved preference. */ }
  try {
    const saved = localStorage.getItem("loopforge.lang");
    if (["vi", "en", "zh"].includes(saved)) lang = saved;
  } catch { /* Restricted storage still permits the platform cookie or VI default. */ }
  return lang;
}
// English is explicit; untranslated UI and unknown values retain their source text.
export const chatT = (zh, vi, en = zh) => {
  const lang = chatLocale();
  return lang === "vi" ? vi : lang === "en" ? en : zh;
};

// Translate only recognized auto-approval UI metadata, never message bodies or logs.
const approvalReviewStates = new Map([
  ["已批准", ["Đã phê duyệt", "Approved"]],
  ["已拒绝", ["Đã từ chối", "Denied"]],
  ["审查不可用", ["Không thể rà soát", "Review unavailable"]],
  ["正在审查操作", ["Đang rà soát thao tác", "Reviewing operation"]],
]);
const approvalReviewModels = new Map([
  ["规则快路径", ["Quy tắc xử lý nhanh", "Rule fast path"]],
  ["熔断保护", ["Bảo vệ ngắt mạch", "Circuit-breaker protection"]],
]);
export function isApprovalReviewStatus(value) {
  return typeof value === "string" && value.startsWith("帮我批准：") && approvalReviewStates.has(value.slice("帮我批准：".length));
}
export function approvalReviewStatusText(value) {
  if (!isApprovalReviewStatus(value)) return value;
  const labels = approvalReviewStates.get(value.slice("帮我批准：".length));
  return labels ? chatT(value, "Phê duyệt tự động: " + labels[0], "Auto-approval: " + labels[1]) : value;
}
export function approvalReviewDetailText(value) {
  if (typeof value !== "string") return value;
  if (value.startsWith("审查模型：")) return chatT("审查模型：", "Mô hình rà soát: ", "Review model: ") + value.slice("审查模型：".length);
  const split = value.indexOf(" · ");
  if (split < 0) return value;
  const model = value.slice(0, split);
  const labels = approvalReviewModels.get(model);
  return labels ? chatT(model, labels[0], labels[1]) + value.slice(split) : value;
}

// Source labels are generated metadata, not filenames, content or protocol IDs.
const artifactSourceLabels = new Map([
  ["AI 生成", ["AI tạo", "AI generated"]],
  ["上传的文件", ["Tệp tải lên", "Uploaded file"]],
  ["已发布", ["Đã phát hành", "Published"]],
  ["已保存", ["Đã lưu", "Saved"]],
  ["已执行", ["Đã thực thi", "Executed"]],
  ["AI 已拒绝", ["AI đã từ chối", "AI rejected"]],
  ["已完成", ["Đã hoàn thành", "Completed"]],
  ["待确认", ["Chờ xác nhận", "Awaiting confirmation"]],
  ["交付物", ["Sản phẩm bàn giao", "Deliverable"]],
]);
export const artifactSourceLabel = source => {
  const labels = artifactSourceLabels.get(source);
  return labels ? chatT(source, ...labels) : source;
};

// Display-only timestamps; never alter the original API values or diagnostic exports.
export function chatDateTime(value) {
  if (!value) return "—";
  const date = new Date(value);
  if (!Number.isFinite(date.getTime())) return "—";
  return date.toLocaleString(({ vi: "vi-VN", en: "en-US", zh: "zh-CN" })[chatLocale()], { hour12: false });
}

// Exact platform-owned generation/diagnostic copy; raw exports and arbitrary CLI output stay unchanged.
const generationDiagnosticLabels = {
  "仅普通项目会话可以选择运行环境": ["Chỉ cuộc trò chuyện dự án thông thường mới có thể chọn môi trường thực thi.", "Only regular project conversations can select an execution environment."],
  "当前无法读取 Git 变更和历史，工作区文件仍可浏览。": ["Hiện không thể đọc các thay đổi và lịch sử Git, nhưng vẫn có thể duyệt tệp workspace.", "Git changes and history cannot be read right now, but workspace files remain browsable."],
  "legacy runner workspace Git is unavailable; start a shared-workspace run on an updated Runner": ["Không thể đọc Git trong workspace của Runner cũ; hãy bắt đầu lượt chạy dùng workspace chung trên Runner đã cập nhật.", "legacy runner workspace Git is unavailable; start a shared-workspace run on an updated Runner"],
  "workspace Git reads require Runner 0.13.6 or later; upgrade the execution machine": ["Đọc Git trong workspace yêu cầu Runner 0.13.6 trở lên; hãy nâng cấp máy thực thi.", "workspace Git reads require Runner 0.13.6 or later; upgrade the execution machine"],
  "会话执行记录已更新，请重新打开后发送": ["Bản ghi thực thi của cuộc trò chuyện đã thay đổi. Hãy mở lại cuộc trò chuyện rồi gửi.", "The conversation execution record has changed. Reopen the conversation before sending."],
  "共享会话已更新，请重新打开后发送": ["Cuộc trò chuyện được chia sẻ đã thay đổi. Hãy mở lại rồi gửi.", "The shared conversation has changed. Reopen it before sending."],
  "此会话正在后台生成": ["Cuộc trò chuyện này đang tạo phản hồi ở chế độ nền.", "This conversation is generating a response in the background."],
  "会话项目与凭据项目不一致": ["Dự án của cuộc trò chuyện không khớp với dự án của thông tin xác thực.", "The conversation project does not match the credentials project."],
  "共享会话不可用，请重新打开": ["Cuộc trò chuyện được chia sẻ không khả dụng. Hãy mở lại.", "The shared conversation is unavailable. Reopen it."],
  "本轮未提交回复，请再试一次": ["Lượt này chưa gửi phản hồi. Vui lòng thử lại.", "No response was submitted for this turn. Please try again."],
  "保存对话失败，请重试": ["Không thể lưu cuộc trò chuyện. Vui lòng thử lại.", "Could not save the conversation. Please try again."],
  "已有对话正在生成，请稍后重试": ["Cuộc trò chuyện đang tạo phản hồi. Vui lòng thử lại sau.", "A conversation is already generating a response. Please try again later."],
  "执行机器未安装当前对话所选的 CLI": ["Máy thực thi chưa cài đặt CLI được chọn cho cuộc trò chuyện này.", "The execution machine does not have the CLI selected for this conversation installed."],
  "请在执行机器上安装该 CLI 并重启 Runner，或切换到这台机器已安装的执行器，或改用其他执行机器。": ["Cài đặt CLI trên máy thực thi rồi khởi động lại Runner, hoặc chọn trình thực thi đã cài đặt trên máy đó hay chuyển sang máy khác.", "Install the CLI on the execution machine and restart Runner, select an executor already installed there, or use another execution machine."],
  "模型服务拒绝访问（HTTP 403）": ["Dịch vụ mô hình từ chối truy cập (HTTP 403).", "The model service denied access (HTTP 403)."],
  "模型服务拒绝访问": ["Dịch vụ mô hình từ chối truy cập.", "The model service denied access."],
  "模型服务要求付款（HTTP 402）": ["Dịch vụ mô hình yêu cầu thanh toán (HTTP 402).", "The model service requires payment (HTTP 402)."],
  "模型服务账户余额不足（HTTP 402）": ["Tài khoản dịch vụ mô hình không đủ số dư (HTTP 402).", "The model service account has insufficient balance (HTTP 402)."],
  "请检查模型服务账户的余额和计费状态。": ["Kiểm tra số dư tài khoản và trạng thái thanh toán của dịch vụ mô hình.", "Check the model service account balance and billing status."],
  "AI 助手生成失败，具体原因见诊断信息": ["Trợ lý AI không thể tạo phản hồi. Xem thông tin chẩn đoán để biết nguyên nhân.", "AI assistant generation failed. See diagnostics for the cause."],
  "AI 助手生成失败，请稍后重试": ["Trợ lý AI không thể tạo phản hồi. Vui lòng thử lại sau.", "AI assistant generation failed. Please try again later."],
  "下载诊断信息交给管理员排查；重试前请检查已执行的操作。": ["Tải thông tin chẩn đoán để quản trị viên kiểm tra; xem lại các thao tác đã thực hiện trước khi thử lại.", "Download diagnostics for an administrator; review completed actions before retrying."],
  "生成已取消或超时，请重试": ["Quá trình tạo phản hồi đã bị hủy hoặc hết thời gian chờ. Vui lòng thử lại.", "Generation was cancelled or timed out. Please retry."],
  "AI 助手已达到执行轮数上限，未能完成回答，请重试": ["Trợ lý AI đã đạt giới hạn số lượt thực thi và chưa hoàn tất phản hồi. Vui lòng thử lại.", "The AI assistant reached its execution turn limit before completing the response. Please retry."],
  "等待正在执行的请求结束后再发送消息。": ["Chờ yêu cầu đang thực thi kết thúc trước khi gửi tin nhắn.", "Wait for the current request to finish before sending a message."],
  "请联系管理员检查提示中的会话路径。": ["Liên hệ quản trị viên để kiểm tra đường dẫn phiên trong thông báo.", "Ask an administrator to check the session path in the notice."],
  "会话绑定的执行机器暂不可用，请等待原机器恢复后重试": ["Máy thực thi gắn với cuộc trò chuyện tạm thời không khả dụng. Chờ máy khôi phục rồi thử lại.", "The execution machine bound to this conversation is unavailable. Retry when it recovers."],
  "会话已固定在原执行机器上，请确认该 Runner 在线后再重试。": ["Cuộc trò chuyện được cố định trên máy thực thi ban đầu; xác nhận Runner đó trực tuyến rồi thử lại.", "The conversation is pinned to the original machine. Confirm that Runner is online before retrying."],
  "工作区仍绑定在其他 LoopForge 实例，请等待该实例恢复后重试": ["Workspace vẫn gắn với instance LoopForge khác. Chờ instance đó khôi phục rồi thử lại.", "The workspace is still bound to another LoopForge instance. Retry when that instance recovers."],
  "请确认持有该工作区的实例仍在线；实例已下线时重试会由当前实例接管。": ["Xác nhận instance giữ workspace vẫn trực tuyến; nếu instance đã ngoại tuyến, lần thử lại sẽ do instance hiện tại tiếp quản.", "Confirm that the instance holding the workspace is online; if it is offline, retrying will let the current instance take over."],
  "请重新发送上一条消息。": ["Vui lòng gửi lại tin nhắn trước.", "Please resend the previous message."],
  "可在对话中安装此执行器，安装后重新发送。": ["Bạn có thể cài đặt trình thực thi này trong cuộc trò chuyện rồi gửi lại.", "Install this executor in the conversation, then resend."],
  "系统已尝试压缩早期历史但仍超出上限，请缩短本轮输入、切换上下文更大的模型，或开启新对话。": ["Hệ thống đã thử rút gọn lịch sử trước đó nhưng vẫn vượt giới hạn. Hãy rút ngắn đầu vào, chọn mô hình có ngữ cảnh lớn hơn hoặc mở cuộc trò chuyện mới.", "Earlier history was compacted but the limit is still exceeded. Shorten the input, use a model with a larger context, or start a new conversation."],
  "执行机器上的 Antigravity 本机登录态不可用，请检查 Runner 账户的 CLI 登录": ["Phiên đăng nhập Antigravity cục bộ trên máy thực thi không khả dụng. Hãy kiểm tra đăng nhập CLI của tài khoản hệ điều hành chạy Runner.", "The local Antigravity login on the execution machine is unavailable. Check the CLI login as the OS user running Runner."],
  "无法准备 Antigravity 的本机登录态": ["Không thể chuẩn bị phiên đăng nhập Antigravity cục bộ.", "Could not prepare the local Antigravity login."],
  "执行机器上的 Claude Code 本机登录态不可用，请检查 Runner 账户的 CLI 登录": ["Phiên đăng nhập Claude Code cục bộ trên máy thực thi không khả dụng. Hãy kiểm tra đăng nhập CLI của tài khoản hệ điều hành chạy Runner.", "The local Claude Code login on the execution machine is unavailable. Check the CLI login as the OS user running Runner."],
  "无法准备 Claude Code 的本机登录态": ["Không thể chuẩn bị phiên đăng nhập Claude Code cục bộ.", "Could not prepare the local Claude Code login."],
  "执行机器上的 Codex 本机登录态不可用，请检查 Runner 账户的 CLI 登录": ["Phiên đăng nhập Codex cục bộ trên máy thực thi không khả dụng. Hãy kiểm tra đăng nhập CLI của tài khoản hệ điều hành chạy Runner.", "The local Codex login on the execution machine is unavailable. Check the CLI login as the OS user running Runner."],
  "无法准备 Codex 的本机登录态": ["Không thể chuẩn bị phiên đăng nhập Codex cục bộ.", "Could not prepare the local Codex login."],
  "无法准备 Antigravity 的账号登录配置": ["Không thể chuẩn bị cấu hình đăng nhập tài khoản Antigravity.", "Could not prepare the Antigravity account login configuration."],
  "该 CLI 不支持使用执行机器的本机登录": ["CLI này không hỗ trợ dùng phiên đăng nhập cục bộ trên máy thực thi.", "This CLI does not support local login on the execution machine."],
  "执行机器上的 CLI 本机登录态不可用，请检查执行机器上的 CLI 登录": ["Phiên đăng nhập CLI cục bộ không khả dụng trên máy thực thi; kiểm tra đăng nhập CLI trên máy đó.", "The CLI login on the execution machine is unavailable. Check the CLI login there."],
  "请在运行 Runner 的系统账户下检查 CLI 登录，或切换到个人凭证。": ["Kiểm tra đăng nhập CLI bằng tài khoản hệ điều hành chạy Runner hoặc chuyển sang thông tin xác thực cá nhân.", "Check the CLI login as the OS user running Runner, or switch to personal credentials."],
  "执行机器版本过低，请升级 Runner 后重试": ["Phiên bản máy thực thi quá cũ. Hãy nâng cấp Runner rồi thử lại.", "The execution machine version is too old. Update Runner and retry."],
  "请升级执行机器上的 Runner 后重试。": ["Hãy nâng cấp Runner trên máy thực thi rồi thử lại.", "Update Runner on the execution machine and retry."],
  "模型服务额度不足，无法继续生成": ["Dịch vụ mô hình không đủ hạn mức để tiếp tục tạo phản hồi.", "The model service has insufficient quota to continue generation."],
  "请检查模型服务的余额或额度。": ["Kiểm tra số dư hoặc hạn mức dịch vụ mô hình.", "Check the model service balance or quota."],
  "Grok Build 模型服务请求过于频繁": ["Dịch vụ mô hình Grok Build đang giới hạn tần suất yêu cầu.", "The Grok Build model service is rate limited."],
  "请等待限流解除；重试前请检查工作区已执行的操作。": ["Chờ giới hạn được gỡ bỏ; kiểm tra các thao tác đã thực hiện trong workspace trước khi thử lại.", "Wait for the rate limit to clear; review completed workspace actions before retrying."],
  "模型服务请求过于频繁（429）": ["Quá nhiều yêu cầu tới dịch vụ mô hình (429).", "Too many requests to the model service (429)."],
  "请稍后再试，或检查模型服务的限流配置。": ["Thử lại sau hoặc kiểm tra cấu hình giới hạn lưu lượng của dịch vụ mô hình.", "Try again later or check the model service rate limits."],
  "模型服务凭据无效或已过期，请检查个人配置后重试": ["Thông tin xác thực dịch vụ mô hình không hợp lệ hoặc đã hết hạn. Kiểm tra cấu hình cá nhân rồi thử lại.", "Model service credentials are invalid or expired. Check personal settings and retry."],
  "请检查所用 CLI 的 API Key 和 Base URL。": ["Kiểm tra API Key và Base URL của CLI đang dùng.", "Check the API Key and Base URL of the CLI in use."],
  "模型服务拒绝访问（403）": ["Dịch vụ mô hình từ chối truy cập (403).", "The model service denied access (403)."],
  "请检查 API Key 的权限及模型访问范围。": ["Kiểm tra quyền của API Key và phạm vi truy cập mô hình.", "Check API Key permissions and model access."],
  "对话内容超过模型的上下文上限": ["Nội dung cuộc trò chuyện vượt giới hạn ngữ cảnh của mô hình.", "The conversation exceeds the model context limit."],
  "请缩短输入、开启新对话，或使用上下文更大的模型。": ["Rút ngắn đầu vào, mở cuộc trò chuyện mới hoặc sử dụng mô hình có ngữ cảnh lớn hơn.", "Shorten the input, start a new conversation, or use a model with a larger context."],
  "所选模型不存在或当前账号无权使用": ["Mô hình đã chọn không tồn tại hoặc tài khoản hiện tại không có quyền sử dụng.", "The selected model does not exist or the current account cannot access it."],
  "请检查模型名称和访问权限，或切换模型。": ["Kiểm tra tên và quyền truy cập mô hình hoặc chuyển sang mô hình khác.", "Check the model name and access permissions, or switch models."],
  "模型服务暂时不可用": ["Dịch vụ mô hình tạm thời không khả dụng.", "The model service is temporarily unavailable."],
  "请稍后再试，或切换模型服务。": ["Thử lại sau hoặc chuyển dịch vụ mô hình.", "Try again later or switch model services."],
  "CLI 与模型服务连接失败或连接中断": ["CLI không kết nối được với dịch vụ mô hình hoặc kết nối bị gián đoạn.", "The CLI could not connect to the model service or the connection was interrupted."],
  "请检查模型服务地址、网络与代理配置。": ["Kiểm tra địa chỉ dịch vụ mô hình, mạng và cấu hình proxy.", "Check the model service address, network, and proxy settings."],
  "CLI 启动或初始化失败": ["CLI không thể khởi chạy hoặc khởi tạo.", "The CLI failed to start or initialize."],
  "请管理员检查 CLI 的安装、目录与文件权限。": ["Nhờ quản trị viên kiểm tra cài đặt CLI, thư mục và quyền tệp.", "Ask an administrator to check CLI installation, directories, and file permissions."],
  "AI 助手生成中断，未返回完整回答，请重试": ["Trợ lý AI bị gián đoạn khi tạo phản hồi và chưa trả về câu trả lời đầy đủ. Vui lòng thử lại.", "AI assistant generation was interrupted before returning a complete answer. Please retry."],
  "CLI 异常退出，未完成本轮回复": ["CLI thoát bất thường, chưa hoàn tất phản hồi lượt này.", "The CLI exited unexpectedly before completing this response."],
  "无法启动工具会话，请重试": ["Không thể khởi chạy phiên công cụ. Vui lòng thử lại.", "Could not start the tool session. Please retry."],
  "请下载诊断信息，检查工具服务配置与连接。": ["Tải thông tin chẩn đoán và kiểm tra cấu hình, kết nối dịch vụ công cụ.", "Download diagnostics and check the tool service configuration and connection."],
  "生成异常中断，请重试": ["Quá trình tạo phản hồi bị gián đoạn bất thường. Vui lòng thử lại.", "Generation was unexpectedly interrupted. Please retry."],
  "请携带诊断编号联系管理员排查服务端日志。": ["Cung cấp ID chẩn đoán cho quản trị viên để kiểm tra log máy chủ.", "Provide the diagnostic ID to an administrator to investigate server logs."],
  "检查已执行操作及工作区状态后再重试；可下载诊断信息排查。": ["Kiểm tra các thao tác đã thực hiện và trạng thái workspace trước khi thử lại; có thể tải thông tin chẩn đoán để điều tra.", "Review completed actions and workspace state before retrying; download diagnostics to investigate."],
  "该轮次没有可用的诊断记录": ["Không có bản ghi chẩn đoán cho lượt này.", "No diagnostic record is available for this turn."],
  "超过 45 秒未收到运行实例心跳，生成已中断": ["Không nhận được heartbeat của instance thực thi trong hơn 45 giây; quá trình tạo phản hồi đã gián đoạn.", "No heartbeat from the execution instance for over 45 seconds; generation was interrupted."],
  "服务端生成已中断，请检查已执行操作后重试": ["Quá trình tạo phản hồi phía máy chủ bị gián đoạn. Kiểm tra các thao tác đã thực hiện rồi thử lại.", "Server-side generation was interrupted. Review completed actions before retrying."],
  "检查已执行操作后再重试；可下载诊断信息排查。": ["Kiểm tra các thao tác đã thực hiện trước khi thử lại; có thể tải thông tin chẩn đoán để điều tra.", "Review completed actions before retrying; download diagnostics to investigate."],
  "现有证据不足以确认失败原因": ["Bằng chứng hiện có chưa đủ để xác định nguyên nhân thất bại.", "Existing evidence is insufficient to identify the failure cause."],
  "未采集到 CLI 版本。": ["Chưa thu thập được phiên bản CLI.", "CLI version was not captured."],
  "进程信号不能单独证明 OOM、管理员操作或宿主机故障。": ["Chỉ tín hiệu tiến trình không đủ để chứng minh OOM, thao tác của quản trị viên hoặc lỗi máy chủ.", "A process signal alone cannot establish OOM, administrator intervention, or host failure."],
  "用户停止前已捕获到 CLI 或上游错误（详见 firstError），可能是导致等待过久的原因": ["Đã ghi nhận lỗi CLI hoặc upstream trước khi người dùng dừng (xem firstError); đây có thể là nguyên nhân chờ quá lâu.", "A CLI or upstream error was captured before the user stopped (see firstError); it may explain the long wait."],
  "只确认平台未继续保存执行状态；无法仅凭此记录区分进程崩溃、服务重启、OOM 或数据库写入中断。": ["Chỉ xác nhận nền tảng ngừng lưu trạng thái thực thi; bản ghi này không đủ để phân biệt tiến trình bị crash, dịch vụ khởi động lại, OOM hoặc gián đoạn ghi cơ sở dữ liệu.", "Only the loss of execution-state persistence is confirmed; this record cannot distinguish a process crash, restart, OOM, or database write interruption."],
  "按 environment.instanceId、generationId 和 lastCheckpointAt 查询平台与宿主机日志。": ["Tra cứu log nền tảng và máy chủ theo environment.instanceId, generationId và lastCheckpointAt.", "Search platform and host logs using environment.instanceId, generationId, and lastCheckpointAt."],
  "本轮已完成；CLI 警告和已恢复的工具错误仍保留供排查": ["Lượt này đã hoàn tất; cảnh báo CLI và lỗi công cụ đã phục hồi vẫn được giữ để chẩn đoán.", "This turn completed; CLI warnings and recovered tool errors are retained for investigation."],
  "本轮尚未结束，当前文件是执行现场快照": ["Lượt này chưa kết thúc; tệp hiện tại là snapshot trạng thái thực thi.", "This turn is still running; the current file is an execution snapshot."],
  "未观察到正在执行的工具；无法仅凭没有输出区分模型推理等待、网络等待或 CLI 内部阻塞。": ["Chưa thấy công cụ đang thực thi; việc không có đầu ra không đủ để phân biệt chờ suy luận, chờ mạng hoặc CLI bị kẹt.", "No executing tools were observed; lack of output cannot distinguish model inference, network waiting, or a CLI stall."],
  "上游拒绝或服务异常已被观察到；账号配置、限流规则及服务内部原因需要上游记录确认。": ["Đã ghi nhận upstream từ chối hoặc dịch vụ bất thường; cần log upstream để xác nhận cấu hình tài khoản, giới hạn lưu lượng và nguyên nhân nội bộ.", "Upstream rejection or service failure was observed; account settings, limits, and internal causes require upstream records."],
  "连接失败的具体网络节点或代理原因未被 CLI 暴露。": ["CLI không cung cấp nút mạng hoặc nguyên nhân proxy cụ thể của lỗi kết nối.", "The CLI did not expose the specific network node or proxy cause."],
  "当前错误能确认执行失败，但不足以单独判定 CLI 内部根因。": ["Lỗi hiện tại xác nhận thực thi thất bại nhưng chưa đủ để xác định nguyên nhân gốc bên trong CLI.", "The error confirms execution failed but is insufficient to determine the CLI's internal root cause."],
  "未记录明确的终止发起方；不能认定为用户主动停止。": ["Chưa ghi nhận rõ bên khởi xướng việc dừng; không thể khẳng định người dùng chủ động dừng.", "No explicit termination initiator was recorded; user cancellation cannot be assumed."],
  "记录中包含真实 requestId，可据此关联上游模型服务或网关日志。": ["Bản ghi chứa requestId thực, có thể dùng để đối chiếu log dịch vụ mô hình upstream hoặc gateway.", "The record contains a real requestId for correlating upstream model service or gateway logs."],
  "记录中包含真实 traceId，可据此关联分布式链路日志。": ["Bản ghi chứa traceId thực, có thể dùng để đối chiếu log truy vết phân tán.", "The record contains a real traceId for correlating distributed tracing logs."],
  "部分证据已按上限截断；首次错误、起始片段及最近记录已分别保留，截断计数见 dropped。": ["Một phần bằng chứng đã bị cắt theo giới hạn; lỗi đầu tiên, đoạn đầu và bản ghi gần nhất được giữ riêng; xem bộ đếm dropped.", "Some evidence was truncated; the first error, initial excerpt, and latest records are retained separately; see dropped."],
  "优先检查 firstError、失败/未完成工具（tools）、termination 和 timeline；无法确认的部分以 unknowns 为准。": ["Ưu tiên kiểm tra firstError, công cụ thất bại/chưa hoàn tất (tools), termination và timeline; xem unknowns cho phần chưa xác định.", "Check firstError, failed/unfinished tools, termination, and timeline first; refer to unknowns for unconfirmed details."],
  "采集平台生命周期、CLI 进程状态、原生错误元数据及工具调用状态；内容为脱敏后的有限片段。": ["Thu thập vòng đời nền tảng, trạng thái tiến trình CLI, metadata lỗi native và trạng thái gọi công cụ; chỉ gồm đoạn giới hạn đã ẩn dữ liệu nhạy cảm.", "Platform lifecycle, CLI process state, native error metadata, and tool call state are collected as limited redacted excerpts."],
  "未采集提示词、思考正文、工具参数、成功工具输出、完整 stdout、环境变量或凭证。": ["Không thu thập prompt, nội dung suy nghĩ, tham số công cụ, đầu ra công cụ thành công, toàn bộ stdout, biến môi trường hoặc thông tin xác thực.", "Prompts, reasoning text, tool parameters, successful tool output, complete stdout, environment variables, and credentials are not collected."],
  "CLI 未暴露的内部网络等待、死锁或上游账号状态无法从本文件确认。": ["Không thể xác nhận từ tệp này các chờ mạng nội bộ, deadlock hoặc trạng thái tài khoản upstream mà CLI không công bố.", "Internal network waits, deadlocks, or upstream account state not exposed by the CLI cannot be established from this file."],
};

// Exact native attachment upload responses; do not rewrite arbitrary filenames or diagnostics.
const attachmentUploadLabels = {
  "附件不能超过 10 MB": ["Tệp đính kèm không được vượt quá 10 MB.", "Attachments must not exceed 10 MB."],
  "请选择文件": ["Vui lòng chọn một tệp.", "Select a file."],
  "文件尚未下载完成，请等待下载结束后再上传。": ["Tệp chưa tải xuống xong. Hãy đợi tải xong rồi tải tệp lên.", "Wait for the file to finish downloading before uploading it."],
  "不能上传空文件": ["Không thể tải lên tệp trống.", "Cannot upload an empty file."],
  "创建附件失败": ["Không thể tạo tệp đính kèm.", "Could not create the attachment."],
  "保存附件失败": ["Không thể lưu tệp đính kèm.", "Could not save the attachment."],
};

 // Translate recognized platform errors only where the UI displays an error.
 // Never translate chat messages, prompts, logs, user names or unknown diagnostics.
 export function chatServerErrorText(value) {
   const text = String(value ?? "");
   const lang = chatLocale();
   const grokErrors = {
     "Grok OAuth Runner is unavailable": ["Grok OAuth 执行机器不可用", "Grok OAuth Runner is unavailable", "Runner OAuth Grok không khả dụng"],
     "Update Runner to enable Grok text": ["请升级执行机器以启用 Grok 文本对话", "Update the Runner to enable Grok text chat", "Hãy cập nhật Runner để bật chat văn bản Grok"],
     "Grok OAuth model discovery failed on the Runner": ["无法从执行机器获取 Grok OAuth 模型列表", "Could not load Grok OAuth models from the Runner", "Không tải được mô hình Grok OAuth từ Runner"],
     "Runner returned an invalid Grok model catalog": ["执行机器返回了无效的 Grok 模型列表", "The Runner returned an invalid Grok model catalog", "Runner trả về danh sách mô hình Grok không hợp lệ"],
     "Sign in to Grok Build on your personal Runner": ["请先在个人执行机器上登录 Grok Build", "Sign in to Grok Build on your personal Runner", "Hãy đăng nhập Grok Build trên Runner cá nhân"],
     "Runner returned an invalid Grok model ID": ["执行机器返回了无效的 Grok 模型 ID", "The Runner returned an invalid Grok model ID", "Runner trả về ID mô hình Grok không hợp lệ"],
     "Grok Build requires a typed personal Runner conversation": ["Grok Build 需要个人 Runner 上的受支持对话", "Grok Build requires a typed personal Runner conversation", "Grok Build yêu cầu cuộc trò chuyện được hỗ trợ trên Runner cá nhân."],
     "Grok Build does not support ACP input": ["Grok Build 不支持 ACP 输入", "Grok Build does not support ACP input", "Grok Build không hỗ trợ đầu vào ACP này."],
     "invalid Grok model or native session": ["Grok 模型或原生会话无效", "invalid Grok model or native session", "Mô hình Grok hoặc phiên native không hợp lệ."],
     "Grok Build requires the owner's authenticated personal Runner": ["Grok Build 需要所有者已登录的个人 Runner", "Grok Build requires the owner's authenticated personal Runner", "Grok Build yêu cầu Runner cá nhân đã xác thực của chủ sở hữu."],
     "Grok prompt is empty or exceeds the size limit": ["Grok 提示词为空或超过大小限制", "Grok prompt is empty or exceeds the size limit", "Prompt Grok trống hoặc vượt quá giới hạn dung lượng."],
     "Grok ACP requires a private owner conversation": ["Grok ACP 需要所有者的私有对话", "Grok ACP requires a private owner conversation", "Grok ACP yêu cầu cuộc trò chuyện riêng của chủ sở hữu."],
     "Grok ACP requires the owner, a workspace lease and no project credentials": ["Grok ACP 需要所有者、工作区租约且不能使用项目凭据", "Grok ACP requires the owner, a workspace lease and no project credentials", "Grok ACP yêu cầu chủ sở hữu, quyền sử dụng workspace và không dùng thông tin xác thực dự án."],
     "Grok ACP requires a stopped standalone LOOP on the personal Runner": ["Grok ACP 需要个人 Runner 上已停止的独立 LOOP", "Grok ACP requires a stopped standalone LOOP on the personal Runner", "Grok ACP yêu cầu LOOP độc lập đã dừng trên Runner cá nhân."],
     "Grok ACP requires the original shared native checkout": ["Grok ACP 需要原始共享 native 工作区", "Grok ACP requires the original shared native checkout", "Grok ACP yêu cầu checkout native dùng chung ban đầu."],
     "Grok Runner authorization or capability changed": ["Grok Runner 授权或能力已变更", "Grok Runner authorization or capability changed", "Quyền hoặc khả năng của Runner Grok đã thay đổi."],
     "Runner returned an invalid Grok process response": ["Runner 返回了无效的 Grok 进程响应", "Runner returned an invalid Grok process response", "Runner trả về phản hồi tiến trình Grok không hợp lệ."],
   };
   const grokTranslation = Object.hasOwn(grokErrors, text) ? grokErrors[text] : undefined;
   if (grokTranslation) return grokTranslation[lang === "en" ? 1 : lang === "vi" ? 2 : 0];
   if (lang === "zh") return text;
   if (Object.hasOwn(attachmentUploadLabels, text)) return attachmentUploadLabels[text][lang === "en" ? 1 : 0];
   const diagnosticLabel = Object.hasOwn(generationDiagnosticLabels, text) ? generationDiagnosticLabels[text] : undefined;
   if (diagnosticLabel) return diagnosticLabel[lang === "en" ? 1 : 0];
   // Diagnostic assessment templates are emitted by the platform, not the CLI.
   const templates = [
     [/^失败阶段：([^；]+)；分类：(.+)$/, (m) => ["Giai đoạn thất bại: "+m[1]+"; phân loại: "+m[2], "Failure phase: "+m[1]+"; classification: "+m[2]]],
     [/^平台记录的结束原因：(.+)$/, (m) => ["Lý do kết thúc ghi nhận bởi nền tảng: "+m[1], "Termination recorded by platform: "+m[1]]],
     [/^最后一次运行实例心跳时间：(.+)$/, (m) => ["Heartbeat instance gần nhất: "+m[1], "Last instance heartbeat: "+m[1]]],
     [/^调用 (.+) 的进程退出码为 (-?\d+)，协议结果为 (.+)$/, (m) => ["Lần gọi "+m[1]+" có mã thoát "+m[2]+", kết quả giao thức "+m[3], "Call "+m[1]+" exited with code "+m[2]+", protocol result "+m[3]]],
     [/^调用 (.+) 首次捕获异常事件：(.+)$/, (m) => ["Lần gọi "+m[1]+" ghi nhận sự kiện lỗi đầu tiên: "+m[2], "Call "+m[1]+" first captured error event: "+m[2]]],
     [/^调用 (.+) 的 CLI 进程启动失败$/, (m) => ["Tiến trình CLI của lần gọi "+m[1]+" không thể khởi chạy", "CLI process for call "+m[1]+" failed to start"]],
     [/^调用 (.+) 收到进程信号 (.+)$/, (m) => ["Lần gọi "+m[1]+" nhận tín hiệu tiến trình "+m[2], "Call "+m[1]+" received process signal "+m[2]]],
     [/^调用 (.+) 在平台记录结束前仍处于运行态，未收到进程退出事件$/, (m) => ["Lần gọi "+m[1]+" vẫn đang chạy trước khi bản ghi nền tảng kết thúc; chưa nhận được sự kiện thoát tiến trình", "Call "+m[1]+" was still running before platform recording ended; no process exit event was received"]],
     [/^调用 (.+) 的 CLI 进程已启动（PID (\d+)），但尚未产生任何 stdout\/stderr 输出$/, (m) => ["Tiến trình CLI của lần gọi "+m[1]+" đã khởi chạy (PID "+m[2]+") nhưng chưa có đầu ra stdout/stderr", "CLI process for call "+m[1]+" started (PID "+m[2]+") but produced no stdout/stderr output"]],
     [/^工具 (.+)（(.+)，来源：(.+)）有开始记录，未收到结束记录$/, (m) => ["Công cụ "+m[1]+" ("+m[2]+", nguồn: "+m[3]+") đã có bản ghi bắt đầu nhưng chưa có bản ghi kết thúc", "Tool "+m[1]+" ("+m[2]+", source: "+m[3]+") has a start record but no end record"]],
     [/^记录到 (\d+) 次工具失败（首个：(.+)（来源：(.+)））；工具错误本身不直接等同于整轮生成失败$/, (m) => ["Đã ghi nhận "+m[1]+" lỗi công cụ (đầu tiên: "+m[2]+", nguồn: "+m[3]+"); lỗi công cụ không đồng nghĩa cả lượt tạo phản hồi thất bại", "Recorded "+m[1]+" tool failures (first: "+m[2]+", source: "+m[3]+"); tool failure does not by itself mean generation failed"]],
     [/^可在平台服务端日志检索 diagnostic=(.+) 与 instance=(.+) 查看完整后台记录。$/, (m) => ["Tìm diagnostic="+m[1]+" và instance="+m[2]+" trong log máy chủ nền tảng để xem bản ghi backend đầy đủ.", "Search platform server logs for diagnostic="+m[1]+" and instance="+m[2]+" for the full backend record."]],
   ];
   for (const [pattern, render] of templates) {
     const match = text.match(pattern);
     if (match) return render(match)[lang === "en" ? 1 : 0];
   }
   if (text === "Grok Build 需要个人 Runner 上已登录 OAuth。请在「机器可用」中选择已登录的 Runner。") {
     return lang === "en"
       ? "Sign in to Grok Build OAuth on your personal Runner, then select it in Available Machines."
       : "Grok Build cần đăng nhập OAuth trên Runner cá nhân; chọn Runner đã đăng nhập trong Máy khả dụng.";
   }
   // Keep canonical errors for credential routing; translate only the displayed copy.
   const sponsored = text.match(/^平台共享 CodeBuddy 支持以下模型（(.*)）。使用其他模型时，请选择已配置个人凭据的执行器$/s);
   if (sponsored) {
     const models = sponsored[1].replaceAll("、", ", ");
     return lang === "en"
       ? `Shared CodeBuddy supports these models (${models}). For other models, select an executor with personal credentials.`
       : `CodeBuddy dùng chung của nền tảng hỗ trợ các mô hình sau (${models}). Để dùng mô hình khác, hãy chọn trình thực thi đã cấu hình thông tin xác thực cá nhân.`;
   }
   if (text === "无法读取安装状态") return lang === "en" ? "Could not read installation status" : "Không đọc được trạng thái cài đặt";
   if (text === "暂时无法查询安装状态。") return lang === "en" ? "Installation status is temporarily unavailable." : "Tạm thời không thể kiểm tra trạng thái cài đặt.";
   if (text === "服务器未找到安装任务，请重试。") return lang === "en" ? "The server could not find the installation task. Please try again." : "Máy chủ không tìm thấy tác vụ cài đặt, vui lòng thử lại.";
   const missing = text.match(/^(?:(Claude Code|Codex|CodeBuddy|OpenCode|Cursor|Kimi Code|Pi|ZCode):\s*)?请先在个人配置中配置 (.+?) API Key 后再使用 \2 (?:模型|Mô hình)$/);
   if (missing) {
     const engine = missing[2];
     return lang === "en"
       ? `${missing[1] ? missing[1] + ": " : ""}Configure the ${engine} API key in Personal settings. Save the provider API key and Base URL (if using a gateway) before selecting the ${engine} model.`
       : `${missing[1] ? missing[1] + ": " : ""}Chưa cấu hình ${engine} API Key trong Cấu hình cá nhân. Hãy lưu API Key và Base URL của nhà cung cấp (nếu dùng gateway) trước khi chọn mô hình ${engine}.`;
   }
   const fillKey = text.match(/^请先填写 (.+?) API Key$/);
   if (fillKey) return lang === "en" ? `Enter the ${fillKey[1]} API key in Personal settings.` : `Hãy nhập ${fillKey[1]} API Key trong Cấu hình cá nhân.`;
   if (text === "服务没有返回可用模型，可以手动添加模型")
     return lang === "en" ? "The service returned no available models. You can add a model ID manually." : "Dịch vụ không trả về mô hình khả dụng. Bạn có thể thêm ID mô hình thủ công.";
   if (text === "模型 ID 无效") return lang === "en" ? "Invalid model ID." : "ID mô hình không hợp lệ.";
   if (text === "Base URL 必须为 HTTP(S) 服务地址，不能包含账号密码、查询参数或片段")
     return lang === "en" ? "The Base URL must be an HTTP(S) service address without credentials, a query, or a fragment." : "Base URL phải là địa chỉ HTTP(S), không chứa thông tin đăng nhập, query hoặc fragment.";
   const listError = text.match(/^获取模型列表失败：(.*)$/s);
   if (listError) return lang === "en" ? `Failed to load models: ${chatServerErrorText(listError[1])}` : `Không tải được danh sách mô hình: ${chatServerErrorText(listError[1])}`;
   const connection = text.match(/^无法连接 (https?:\/\/\S+?)：(.*)$/s);
   if (connection) return lang === "en" ? `Could not connect to ${connection[1]}: ${connection[2]}` : `Không kết nối được ${connection[1]}: ${connection[2]}`;
   const rejected = text.match(/^(.*?) 拒绝了 API Key（HTTP (401|403)）$/);
   if (rejected) return lang === "en" ? `${rejected[1]} rejected the API key (HTTP ${rejected[2]}). Check the key and Base URL.` : `${rejected[1]} từ chối API Key (HTTP ${rejected[2]}). Hãy kiểm tra key và Base URL.`;
   return text;
 }
