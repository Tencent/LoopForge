package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type botIdentityHandlers struct {
	*deps
	// publicURL resolves the platform's external address on each use, so an
	// address a platform administrator saves on the management page applies to
	// the next binding link without a restart.
	publicURL func() string
}

// platformAddress is the resolved external address, empty when unset.
func (h *botIdentityHandlers) platformAddress() string {
	if h == nil || h.publicURL == nil {
		return ""
	}
	return strings.TrimRight(strings.TrimSpace(h.publicURL()), "/")
}

func (h *botIdentityHandlers) currentUser(c *gin.Context) (domain.User, bool) {
	// Binding is an interactive login operation, never a Bearer-token operation.
	if _, ok := bearerToken(c.Request); ok {
		c.JSON(401, gin.H{"error": "请使用平台网页登录确认身份"})
		return domain.User{}, false
	}
	current, ok := h.requestUser(c.Request, false)
	if !ok || current == nil || current.IsGuest || current.ID <= 0 {
		c.JSON(401, gin.H{"error": "请先登录平台"})
		return domain.User{}, false
	}
	user, ok := h.repo.User(current.ID)
	if !ok {
		c.JSON(401, gin.H{"error": "平台账号不存在"})
		return user, false
	}
	return user, true
}

// binding serves the status and claim steps of the web confirmation. Both
// re-check that the configuration still exists and is enabled and that the
// signed-in account may use its project, and return what the page displays:
// channel, Bot, project and the masked original sender.
func (h *botIdentityHandlers) binding(c *gin.Context) {
	user, ok := h.currentUser(c)
	if !ok {
		return
	}
	c.Header("Cache-Control", "no-store")
	var input struct {
		Token string `json:"token"`
	}
	if c.ShouldBindJSON(&input) != nil || len(input.Token) != 64 {
		c.JSON(400, gin.H{"error": "绑定链接无效"})
		return
	}
	status, err := h.repo.BotBindingChallengeStatus(input.Token, user.ID, time.Now().UTC())
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	meta, err := h.bindingMeta(input.Token, user)
	if err != nil {
		c.JSON(403, gin.H{"error": err.Error()})
		return
	}
	if strings.HasSuffix(c.Request.URL.Path, "/claim") && status != "confirmed" {
		if !botBindingSameOrigin(c) {
			c.JSON(403, gin.H{"error": "请从平台绑定页面操作"})
			return
		}
		code, err := h.repo.ClaimBotBindingChallenge(input.Token, user.ID, time.Now().UTC())
		if err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		meta["status"], meta["loginName"], meta["command"] = "claimed", user.LoginName, "/bind "+code
		c.JSON(200, meta)
		return
	}
	meta["status"], meta["loginName"] = status, user.LoginName
	c.JSON(200, meta)
}

// bindingMeta loads the configuration of a link and verifies it is usable by
// user. Legacy WeCom links without a configuration show the channel only.
func (h *botIdentityHandlers) bindingMeta(token string, user domain.User) (gin.H, error) {
	configID, channel, mask, err := h.repo.BotBindingChallengeInfo(token)
	if err != nil {
		return nil, err
	}
	meta := gin.H{"channel": domain.NotificationBot{Channel: channel}.ChannelKind(), "channelName": botChannelName(domain.NotificationBot{Channel: channel}), "sender": mask}
	if configID == "" {
		return meta, nil
	}
	bot, err := h.repo.NotificationBot(configID)
	if err != nil || !bot.Enabled || !bot.InteractionEnabled {
		return nil, errors.New("该机器人已停用或删除，绑定链接失效")
	}
	project, ok := h.repo.Project(bot.ProjectID)
	if !ok || !botProjectMember(project, user, h.repo.IsPlatformAdmin(user.LoginName)) {
		return nil, errors.New("当前平台账号没有该机器人所属项目的执行权限")
	}
	meta["botName"], meta["projectName"] = bot.Name, project.Name
	return meta, nil
}

// botProjectMember mirrors botExecutionUser: owner, platform admin or a
// non-viewer member.
func botProjectMember(project domain.Project, user domain.User, admin bool) bool {
	if admin || project.OwnerID == user.ID {
		return true
	}
	for _, member := range project.Members {
		if member.UserID == user.ID && !strings.EqualFold(strings.TrimSpace(member.Role), "viewer") {
			return true
		}
	}
	return false
}
func botBindingSameOrigin(c *gin.Context) bool {
	origin, err := url.Parse(c.GetHeader("Origin"))
	return err == nil && (origin.Scheme == "http" || origin.Scheme == "https") && origin.Host == c.Request.Host
}
func (h *botIdentityHandlers) list(c *gin.Context) {
	user, ok := h.currentUser(c)
	if !ok {
		return
	}
	bindings, err := h.repo.BotUserBindings(user.ID)
	if err != nil {
		respond(c, err)
		return
	}
	for i := range bindings {
		if bindings[i].ConfigID != "" {
			if bot, err := h.repo.NotificationBot(bindings[i].ConfigID); err == nil {
				bindings[i].BotName = bot.Name
			}
		}
		if bindings[i].Channel == "" {
			bindings[i].Channel = domain.BotChannelWeCom
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, bindings)
}
func (h *botIdentityHandlers) remove(c *gin.Context) {
	user, ok := h.currentUser(c)
	if !ok {
		return
	}
	if !botBindingSameOrigin(c) {
		c.JSON(403, gin.H{"error": "请从个人配置解除绑定"})
		return
	}
	if err := h.repo.RevokeBotUserBinding(c.Param("id"), user.ID, time.Now().UTC()); err != nil {
		c.JSON(404, gin.H{"error": "绑定不存在"})
		return
	}
	c.Status(204)
}
func botIdentityCommand(content string) string {
	text := strings.TrimSpace(content)
	if strings.HasPrefix(text, "@") {
		if _, rest, ok := strings.Cut(text, " "); ok {
			text = strings.TrimSpace(rest)
		}
	}
	return text
}

// Only platform login nominates an account. The trusted callback from the
// original sender must submit the browser-only code before it takes effect.
func (h *botIdentityHandlers) message(bot domain.NotificationBot, item domain.BotInteraction, languages ...locale.Language) (bool, string, error) {
	lang := locale.Chinese
	if len(languages) > 0 {
		lang = languages[0]
	}
	text := botIdentityCommand(item.Content)
	channel := botChannelName(bot)
	scope := bot.IdentityScope()
	if text == "/unbind" || text == "解除绑定" {
		binding, err := h.repo.BotUserBinding(scope, item.SenderID)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return true, lang.Text("当前", "This ", "Tài khoản ") + channel + lang.Text("账号尚未绑定平台账号。发送“绑定账号”可进行关联。", " account is not linked. Send /bind to link it.", " hiện chưa liên kết với tài khoản nền tảng. Gửi /bind để liên kết."), nil
		}
		if err != nil {
			return true, "", err
		}
		if err := h.repo.RevokeBotUserBinding(binding.ID, binding.UserID, time.Now().UTC()); err != nil {
			return true, "", err
		}
		return true, lang.Text("已解除当前", "Unlinked this ", "Đã hủy liên kết tài khoản ") + channel + lang.Text("账号与平台账号的绑定，旧确认码已失效。需要重新关联时，请发送“绑定账号”。", " account. Older verification codes are invalid. Send /bind to link again.", " khỏi nền tảng; các mã xác nhận cũ đã hết hiệu lực. Gửi /bind để liên kết lại."), nil
	}

	if strings.HasPrefix(text, "/bind ") {
		binding, err := h.repo.ConfirmBotUserBinding(bot, item.SenderID, strings.TrimSpace(strings.TrimPrefix(text, "/bind ")), time.Now().UTC())
		if err != nil {
			return true, lang.Text(err.Error(), englishErrorMessage(err.Error(), http.StatusBadRequest), lang.Message(err.Error())), nil
		}
		user, ok := h.repo.User(binding.UserID)
		if !ok {
			return true, lang.Text("平台账号不存在，请在个人配置解除后重新绑定。", "The platform account no longer exists. Unlink and try again in personal settings.", "Tài khoản nền tảng không còn tồn tại. Hãy hủy liên kết trong Cài đặt cá nhân rồi thử lại."), nil
		}
		return true, lang.Text("已绑定平台账号「", "Linked platform account \u201c", "Đã liên kết tài khoản nền tảng \u201c") + user.LoginName + lang.Text("」。后续操作将使用你的身份、个人凭据和项目权限。请重新发送刚才的请求。", "\u201d. Future operations use your identity, credentials, and project permissions. Send your request again.", "\u201d. Các thao tác tiếp theo sẽ dùng danh tính, thông tin xác thực và quyền dự án của bạn. Hãy gửi lại yêu cầu."), nil
	}
	explicit := text == "绑定账号" || text == "/bind" || strings.EqualFold(text, "bind account")
	if explicit {
		if binding, err := h.repo.BotUserBinding(scope, item.SenderID); err == nil {
			if user, ok := h.repo.User(binding.UserID); ok {
				return true, lang.Text("当前已绑定「", "Already linked to \u201c", "Hiện đã liên kết với \u201c") + user.LoginName + lang.Text("」。发送 /unbind 或在平台个人配置中解除绑定。", "\u201d. Send /unbind or unlink in personal settings.", "\u201d. Gửi /unbind hoặc hủy liên kết trong Cài đặt cá nhân."), nil
			}
		}
	}
	_, err := h.repo.BotUserBinding(scope, item.SenderID)
	if err == nil {
		if bot.ChannelKind() == domain.BotChannelTelegram && (text == "/start" || strings.HasPrefix(text, "/start ")) {
			return true, lang.Text("已连接 LoopForge Bot，可直接发送需求或问题；发送 /new 开启新对话，发送 /unbind 解除绑定。", "Connected to LoopForge Bot. Send a message to begin, /new for a fresh conversation, or /unbind to unlink.", "Đã kết nối với LoopForge Bot. Hãy nhắn yêu cầu hoặc câu hỏi; gửi /new để tạo hội thoại mới hoặc /unbind để hủy liên kết."), nil
		}
		return false, "", nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return true, "", err
	}
	address := h.platformAddress()
	if !domain.UsablePublicURL(address) {
		return true, lang.Text("请先关联平台账号。平台还没有配置对外访问地址，生成不了绑定链接：请平台管理员在「平台管理 → 外部访问地址」里填写用户能打开的平台地址。", "Link your platform account first. A platform administrator needs to configure a public address in Platform settings before a link can be generated.", "Hãy liên kết tài khoản nền tảng trước. Quản trị viên cần cấu hình địa chỉ truy cập bên ngoài trong Quản trị nền tảng để tạo liên kết."), nil
	}
	token, err := h.repo.NewBotBindingChallenge(bot, item.SenderID, time.Now().UTC(), explicit)
	switch {
	case errors.Is(err, repo.ErrBotBindingPending):
		return true, lang.Text("请先打开上一条消息中的绑定链接完成确认（15 分钟内有效）。需要新链接时发送“绑定账号”。", "Open the link from the previous message within 15 minutes. Send /bind to request a new link.", "Hãy mở liên kết trong tin nhắn trước để xác nhận (hiệu lực 15 phút). Gửi /bind để lấy liên kết mới."), nil
	case errors.Is(err, repo.ErrBotBindingRateLimited):
		return true, lang.Text("获取绑定链接过于频繁，请稍后再试。", "Too many requests for a binding link. Try again later.", "Bạn đã yêu cầu liên kết quá nhiều lần. Vui lòng thử lại sau."), nil
	case err != nil:
		return true, "", err
	}
	link := address + "/bot-bind.html#request=" + url.QueryEscape(token)
	if bot.ChannelKind() != domain.BotChannelWeCom {
		// Feishu and DingTalk replies are plain text: Markdown link syntax
		// is shown verbatim and auto-linking swallows the closing bracket,
		// so the URL stands alone on its own line.
		return true, lang.Text("请先关联你的平台账号（链接 15 分钟内有效）：\n", "Link your platform account within 15 minutes:\n", "Hãy liên kết tài khoản nền tảng trong vòng 15 phút:\n") + link + lang.Text("\n登录确认后，将页面上的 /bind 确认码发回当前 Bot。其他人点击链接不会直接完成绑定。", "\nSign in and send the /bind code from the page back to this Bot to confirm the link.", "\nSau khi đăng nhập xác nhận, hãy gửi lại mã /bind từ trang đó cho Bot này để hoàn tất."), nil
	}
	return true, lang.Text("请先[关联你的平台账号](", "[Link your platform account](", "Hãy [liên kết tài khoản nền tảng](") + link + lang.Text(")（15 分钟内有效）。登录确认后，将页面上的 /bind 确认码发回当前 Bot。其他人点击链接不会直接完成绑定。", ") within 15 minutes. Sign in and send the /bind code from the page back to this Bot.", ") trong vòng 15 phút, rồi gửi mã /bind lại cho Bot."), nil
}
