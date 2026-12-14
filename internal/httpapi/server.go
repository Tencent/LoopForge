package httpapi

import (
	"compress/gzip"
	"context"
	"crypto/subtle"
	"flag"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	stdsync "sync"
	"time"

	deployassets "agentflow/deploy"
	apidocs "agentflow/docs/api"
	"agentflow/internal/application"
	"agentflow/internal/auth"
	"agentflow/internal/config"
	"agentflow/internal/domain"
	"agentflow/internal/engine"
	"agentflow/internal/knowledge"
	"agentflow/internal/locale"
	"agentflow/internal/mcpserver"
	"agentflow/internal/notification"
	"agentflow/internal/observability"
	"agentflow/internal/platformupdate"
	"agentflow/internal/preview"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"agentflow/internal/schedule"
	"agentflow/internal/tracker"
	webassets "agentflow/web"

	"github.com/gin-gonic/gin"
)

// deps 聚合所有领域 handler 共享的基础依赖与跨领域行为。
type deps struct {
	repo          *repo.Store
	engine        *engine.Engine
	sync          *tracker.Service
	schedule      *schedule.Service
	authClient    *auth.Client
	knowledgeSvc  *knowledge.Service
	knowledgeExec *knowledge.Executor
	api           http.Handler
	// passwordAttempts is this server's brute-force budget (auth_password.go).
	passwordAttempts *passwordLimiter
}

// configureSync 是跨领域共享的依赖配置行为（mcp/issues/sync 都调用）。
func (d deps) configureSync(cfg domain.SyncConfig) {
	if d.sync == nil {
		return
	}
	d.sync.ConfigureWithStore(cfg, d.repo)
}

// getAuthClient 挂 deps（token 鉴权与 auth 流程共用）。
func (d deps) getAuthClient() *auth.Client {
	if d.authClient == nil {
		d.authClient = auth.NewClientFromEnv()
	}
	return d.authClient
}

// Server 组合各领域 handler，仅保留服务级端点与入口装配。
// 领域 handler 一律以指针持有：deps 是共享指针，schedule 服务装配后
// 对所有领域可见；需要跨领域协作的领域（issues → tasks/stream）显式注入。
type Server struct {
	*deps
	auth            *authHandlers // auth.go
	github          *githubHandlers
	users           *usersHandlers // users.go
	sshHostTrust    *sshHostTrustHandlers
	httpsHostTrust  *httpsHostTrustHandlers
	platformSetting *platformSettingsHandlers
	platformUpdates *platformUpdateHandlers
	httpHostTrust   *gitHTTPHostTrustHandlers
	projects        *projectsHandlers
	plugins         *pluginHandlers
	memories        *memoryHandlers
	squads          *squadHandlers
	credentials     *projectCredentialsHandlers
	insights        *insightsHandlers
	businessDomains *businessDomainsHandlers
	catalog         *catalogHandlers // catalog.go
	assetBundles    *assetBundleHandlers
	mcp             *mcpHandlers      // mcp.go
	market          *marketHandlers   // mcp_market.go
	skillhub        *skillhubHandlers // skillhub_market.go
	integrations    *integrationHandlers
	issues          *issuesHandlers   // issues.go（依赖 tasks/stream）
	tasks           *tasksHandlers    // tasks.go
	runs            *runsHandlers     // runs.go
	previews        *previewsHandlers // run_preview.go
	browser         *browserHandlers  // browser.go
	stream          *streamHandlers   // stream.go
	runners         *runnersHandlers  // runners.go
	schedule        *scheduleHandlers // schedule.go（align.go 并入）
	tokens          *tokenHandlers    // auth_tokens.go
	syncAPI         *syncHandlers     // tracker.go
	notifications   *notificationHandlers
	botInteractions *botInteractionHandlers
	botIdentities   *botIdentityHandlers
	know            *knowledgeHandlers // knowledge.go / knowledge_proxy.go
	evolution       *evolutionHandlers // evolution.go / evolution_jobs.go
}

func New(s *repo.Store, e *engine.Engine, syncSvc *tracker.Service, basicUser, basicPass string) *gin.Engine {
	return NewWithNotifications(s, e, syncSvc, basicUser, basicPass, notification.New(s))
}

func NewWithNotifications(s *repo.Store, e *engine.Engine, syncSvc *tracker.Service, basicUser, basicPass string, notifications *notification.Service) *gin.Engine {
	return newWithNotifications(s, e, syncSvc, basicUser, basicPass, notifications, nil, nil)
}

func (b *Background) gate() <-chan struct{} {
	if b == nil {
		return nil
	}
	return b.recoveryGate
}

// NewWithNotificationsAndBackground ties autonomous group follow-ups to the
// caller's shutdown context. The returned stop function cancels and joins them.
// Cancelling ctx stops claiming; running work is only cancelled by Stop.
func NewWithNotificationsAndBackground(ctx context.Context, s *repo.Store, e *engine.Engine, syncSvc *tracker.Service, basicUser, basicPass string, notifications *notification.Service, opts BackgroundOptions) (*gin.Engine, *Background) {
	bg := &Background{recoveryGate: opts.RecoveryGate, sopDetectionContext: ctx}
	router := newWithNotifications(s, e, syncSvc, basicUser, basicPass, notifications, bg, func(h *assistantHandlers, runs *runsHandlers) {
		h.startSessionJanitor(ctx)
		h.startAttachmentSweeper(ctx)
	})
	return router, bg
}

func newWithNotifications(s *repo.Store, e *engine.Engine, syncSvc *tracker.Service, basicUser, basicPass string, notifications *notification.Service, bg *Background, startBackground func(*assistantHandlers, *runsHandlers)) *gin.Engine {
	knowledgeSvc := knowledge.NewService(s, randomID)
	knowledgeExec := knowledge.NewExecutor(knowledgeSvc)
	d := &deps{repo: s, engine: e, sync: syncSvc, authClient: auth.NewClientFromEnv(), knowledgeSvc: knowledgeSvc, knowledgeExec: knowledgeExec, passwordAttempts: newPasswordLimiter()}
	if trustGatewayIdentityHeaders() && strings.TrimSpace(os.Getenv("AGENTFLOW_IDENTITY_HEADER_SECRET")) == "" {
		log.Printf("warning: AGENTFLOW_TRUST_IDENTITY_HEADERS is on without AGENTFLOW_IDENTITY_HEADER_SECRET; any loopback caller without forwarding headers, including a proxy that passes client headers through, can sign in as any user")
	}
	if err := ensureDefaultMCPsForAllProjects(s); err != nil {
		log.Printf("ensure default project MCPs: %v", err)
	} else {
		d.configureSync(s.SyncConfig())
	}
	tasks := &tasksHandlers{deps: d}
	stream := &streamHandlers{deps: d, clarifyCancels: map[string]context.CancelFunc{}, clarifyRepoLock: map[string]*stdsync.Mutex{}}
	stream.jobs = newClarifyHub(stream)
	stream.predecessor = bg.gate()
	stream.clarifyRun = stream.executeClarify
	if flag.Lookup("test.v") != nil {
		stream.clarifyRun = testClarifyExec
	}
	runnerControls := newRunnerControlHub()
	runnerControls.sshHostLookup = s.PlatformSSHKnownHosts
	runnerControls.successor = relayRunnerWorkspaceToSuccessor(e)
	if bg != nil {
		bg.runnerControls = runnerControls
	}
	if e != nil {
		e.WorkspaceCheckpointTransport = func(ctx context.Context, run domain.Run, request domain.RunnerWorkspaceRequest) (domain.RunnerWorkspaceResponse, error) {
			return runnerControls.requestWorkspace(ctx, e.RunExecutionRunner(run), request)
		}
		e.ConfigureKnowledge(knowledgeExec)
		e.PersonalCLIModel = personalCLIModel
	}
	api := &Server{
		deps:            d,
		notifications:   &notificationHandlers{deps: d, service: notifications},
		auth:            &authHandlers{deps: d},
		github:          newGitHubHandlers(d),
		users:           &usersHandlers{deps: d},
		sshHostTrust:    &sshHostTrustHandlers{deps: d, hosts: s.SSHHostTrustRepo, runnerControls: runnerControls},
		httpsHostTrust:  &httpsHostTrustHandlers{deps: d, hosts: s.HTTPSHostTrustRepo, lookupIP: net.DefaultResolver.LookupNetIP},
		platformSetting: &platformSettingsHandlers{deps: d, envPublicURL: func() string { return notifications.PublicURL }},
		platformUpdates: &platformUpdateHandlers{deps: d, catalog: platformupdate.NewCatalog()},
		httpHostTrust:   &gitHTTPHostTrustHandlers{deps: d, hosts: s.GitHTTPHostTrustRepo},
		catalog:         &catalogHandlers{deps: d},
		assetBundles:    &assetBundleHandlers{deps: d},
		businessDomains: &businessDomainsHandlers{deps: d},
		insights:        &insightsHandlers{deps: d},
		projects:        &projectsHandlers{deps: d},
		plugins:         &pluginHandlers{deps: d},
		memories:        &memoryHandlers{deps: d},
		squads:          &squadHandlers{deps: d},
		credentials:     &projectCredentialsHandlers{deps: d},
		mcp:             &mcpHandlers{deps: d},
		market:          &marketHandlers{deps: d},
		skillhub:        &skillhubHandlers{deps: d, client: newSkillhubClientFromEnv()},
		integrations:    &integrationHandlers{deps: *d},
		issues:          &issuesHandlers{deps: d, tasks: tasks, stream: stream},
		tasks:           tasks,
		runs:            &runsHandlers{deps: d, runnerControls: runnerControls, evalJobs: newRunEvalHub()},
		previews:        &previewsHandlers{deps: d},
		browser:         &browserHandlers{deps: d, runnerControls: runnerControls},
		stream:          stream,
		runners:         &runnersHandlers{deps: d, runnerWaiters: newRunnerWaiterRegistry(), runnerControls: runnerControls, runnerBindCodes: map[string]runnerBindCode{}},
		schedule:        &scheduleHandlers{deps: d},
		tokens:          &tokenHandlers{deps: d},
		syncAPI:         &syncHandlers{deps: d},
		know:            &knowledgeHandlers{deps: d, svc: knowledgeSvc, exec: knowledgeExec, legacy: knowledge.NewLegacyService(s, randomID), activity: &knowledgeActivityLog{}},
		evolution:       newEvolutionHandlers(d),
	}
	e.WorkspaceActive = func(run domain.Run) bool { return api.runs.terminals.HasRunScope(run.ID) }
	e.ResolveGitCommitIdentity = func(ctx context.Context, _ int64, cred domain.GitHTTPCredentialSecret) (string, string) {
		return resolveGitCommitIdentity(ctx, s, cred)
	}
	api.catalog.notifications = api.notifications
	api.schedule.notifications = api.notifications
	if syncSvc != nil {
		e.MergeIntoBranch = syncSvc.EnsureAndMergeBranchMR
		e.FindBranchMR = syncSvc.FindBranchMR
		e.FindRunBranchMR = syncSvc.FindRunBranchMR
		e.FindBranchMRAsRun = syncSvc.FindBranchMRAsRun
		e.FindBranchMRsInto = syncSvc.FindBranchMRsInto
	}
	// Wake long-polling CLI runners the moment the engine queues a task.
	e.SetRunnerDispatchNotify(func(provider string) { api.runners.runnerWaiters.notify([]string{provider}) })
	// Push durable task controls (cancel) to connected runners over WebSocket.
	e.SetRunnerControlNotify(api.runners.runnerControls.sendControl)
	sched := schedule.New(s, syncSvc, api.schedule.dispatchScheduled)
	sched.SetBaselineGuard(api.schedule.guardScheduledBaseline)
	sched.SetRunDispatcher(api.schedule.dispatchScheduledRun)
	// deps 由所有领域共享，schedule 服务就绪后回填一次即全局可见。
	d.schedule = sched
	api.runners.startRunnerSweeper()
	replayContext := context.Background()
	if bg != nil && bg.sopDetectionContext != nil {
		replayContext = bg.sopDetectionContext
	}
	go api.evolution.monitorReplays(replayContext, bg.gate())
	if bg != nil && bg.sopDetectionContext != nil {
		go api.evolution.monitorSOPDetection(bg.sopDetectionContext, bg.gate())
		runAfterGate(bg.gate(), func() { api.issues.startDependencyDispatcher(bg.sopDetectionContext) })
	}
	runAfterGate(bg.gate(), stream.recoverClarifyJobs)
	g := gin.New()
	g.HandleMethodNotAllowed = true
	// master(net/http) 对带尾斜杠的 /api 子树路径按各自 handler 语义返回
	// 405/404；gin 默认会 301 重定向到无斜杠路径，行为不同，关闭之。
	g.RedirectTrailingSlash = false
	g.Use(api.previews.previewHost())
	g.Use(api.browser.devServerHost())
	// gin 只有在显式注册 NoMethod 后才会对"路径匹配但方法不符"返回 405，
	// 否则落入 404；这里同时把 405 响应统一成 JSON 形态。
	g.NoMethod(func(c *gin.Context) {
		// gin 的 :id 通配路由会把 "/api/repositories/"（尾斜杠）匹配成
		// "方法不符"；master(net/http) 对这类请求按子树 handler 的空 id
		// 语义返回 404/405，这里先走兼容层再落 405。
		if masterTrailingSlashCompat(c, api) {
			return
		}
		c.JSON(http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	})
	g.Use(logging(), securityHeaders(), cors(), gzipMaybe(), requestLanguage())
	g.Use(api.tokens.userAccessAuth())
	if basicUser != "" && basicPass != "" {
		g.Use(basicAuth(basicUser, basicPass))
	}
	g.Use(d.runWriteGuard(), d.assetWriteGuard())

	g.GET("/api/notification-bots", api.notifications.bots)
	g.POST("/api/notification-bots", api.notifications.bots)
	g.PUT("/api/notification-bots/:id", api.notifications.bot)
	g.DELETE("/api/notification-bots/:id", api.notifications.bot)
	g.GET("/api/notification-bots/:id/sessions", api.notifications.sessions)
	g.POST("/api/notification-bots/:id/test", api.notifications.test)
	g.POST("/api/notification-bots/:id/targets/verify", api.notifications.verifyTarget)
	g.POST("/api/notification-preview", api.notifications.preview)
	g.GET("/api/notification-deliveries", api.notifications.deliveries)
	g.POST("/api/notification-deliveries/:deliveryId/retry", api.notifications.retry)
	g.POST("/api/notification-deliveries/:deliveryId/confirm", api.notifications.retry)

	// --- auth & users ---
	g.GET("/api/health", api.health)
	g.GET("/api/platform/release", api.platformRelease)
	g.GET("/api/auth/current", api.auth.authCurrent)
	g.POST("/api/auth/password", api.auth.authPassword)
	g.GET("/api/auth/setup", api.auth.authSetup)
	g.POST("/api/auth/register", api.auth.authRegister)
	g.GET("/api/auth/local", api.auth.authLocal)
	g.POST("/api/auth/local", api.auth.authLocal)
	g.GET("/api/auth/gongfeng", api.auth.gongfengOAuthStatus)
	g.GET("/api/auth/gongfeng/start", api.auth.gongfengOAuthStart)
	g.GET("/api/auth/gongfeng/callback", api.auth.gongfengOAuthCallback)
	g.GET("/api/auth/github", api.github.status)
	g.PUT("/api/auth/github/config", api.github.configure)
	g.POST("/api/auth/github/device", api.github.start)
	g.POST("/api/auth/github/poll", api.github.poll)
	g.GET("/api/auth/github/repositories", api.github.repositories)
	g.GET("/api/auth/exchange", api.auth.authExchange)
	g.POST("/api/auth/exchange", api.auth.authExchange)
	g.POST("/api/auth/logout", api.auth.authLogout)
	g.GET("/api/auth/photo", api.auth.authPhoto)
	g.GET("/api/auth/photo/:spec/:username", api.auth.authPhoto)
	g.GET("/api/auth/tokens", api.tokens.authTokens)
	g.POST("/api/auth/tokens", api.tokens.authTokens)
	g.POST("/api/auth/tokens/:id/reveal", api.tokens.authTokenReveal)
	g.DELETE("/api/auth/tokens/:id", api.tokens.authToken)
	g.GET("/api/users", api.users.users)
	g.GET("/api/platform/admins", api.users.platformAdmins)
	g.PUT("/api/platform/admins", api.users.platformAdmins)
	g.GET("/api/platform/accounts", api.users.platformAccounts)
	g.POST("/api/platform/accounts", api.users.platformAccounts)
	g.PUT("/api/platform/accounts/:id/password", api.users.resetPlatformAccountPassword)
	g.PUT("/api/platform/accounts/:id/disabled", api.users.setPlatformAccountDisabled)
	g.GET("/api/platform/model-keys", api.users.platformModelKeyList)
	g.GET("/api/platform/model-keys/:provider", api.users.platformModelKeys)
	g.PUT("/api/platform/model-keys/:provider", api.users.platformModelKeys)
	g.DELETE("/api/platform/model-keys/:provider", api.users.platformModelKeys)
	g.POST("/api/platform/model-keys/:provider/probe", api.users.probePlatformModelKey)
	// The single shared CodeBuddy key endpoint stays for older cached
	// frontends; the page now calls /api/platform/model-keys/:provider.
	g.GET("/api/platform/codebuddy-key", api.users.platformCodeBuddyKey)
	g.PUT("/api/platform/codebuddy-key", api.users.platformCodeBuddyKey)
	g.DELETE("/api/platform/codebuddy-key", api.users.platformCodeBuddyKey)
	g.GET("/api/platform/git-ssh-hosts", api.sshHostTrust.list)
	g.POST("/api/platform/git-ssh-hosts", api.sshHostTrust.save)
	g.DELETE("/api/platform/git-ssh-hosts", api.sshHostTrust.remove)
	g.POST("/api/platform/git-ssh-hosts/preview", api.sshHostTrust.preview)
	g.PUT("/api/platform/git-ssh-hosts/:host", api.sshHostTrust.save)
	g.DELETE("/api/platform/git-ssh-hosts/:host", api.sshHostTrust.remove)
	g.GET("/api/platform/git-https-hosts", api.httpsHostTrust.list)
	g.POST("/api/platform/git-https-hosts/preview", api.httpsHostTrust.preview)
	g.POST("/api/platform/git-https-hosts", api.httpsHostTrust.save)
	g.PUT("/api/platform/git-https-hosts/:host", api.httpsHostTrust.save)
	g.DELETE("/api/platform/git-https-hosts/:host", api.httpsHostTrust.remove)
	g.GET("/api/git-https-hosts", api.httpsHostTrust.choices)
	g.GET("/api/platform/public-url", api.platformSetting.publicURL)
	g.GET("/api/platform/updates", api.platformUpdates.versions)
	g.POST("/api/platform/updates", api.platformUpdates.upgrade)
	g.PUT("/api/platform/public-url", api.platformSetting.publicURL)
	g.DELETE("/api/platform/public-url", api.platformSetting.publicURL)
	g.GET("/api/platform/git-http-hosts", api.httpHostTrust.list)
	g.POST("/api/platform/git-http-hosts", api.httpHostTrust.save)
	g.DELETE("/api/platform/git-http-hosts/:host", api.httpHostTrust.remove)
	g.GET("/api/git-http-hosts", api.httpHostTrust.choices)
	// master(net/http) 的 /api/users/ 子树只接受 PUT /api/users/<id>/credentials
	// 一种形态，其余任何方法/子路径都走 method(w) → 405 JSON。
	g.Any("/api/users/:id/credentials", func(c *gin.Context) {
		if c.Request.Method != http.MethodPut {
			c.JSON(http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
			return
		}
		api.users.user(c)
	})
	// 工蜂 Git Token 校验：只允许当前登录用户校验自己的令牌。
	g.GET("/api/users/:id/git-token/verify", api.users.verifyGitToken)
	g.POST("/api/users/:id/git-token/verify", api.users.verifyGitToken)
	g.GET("/api/users/:id/git-ssh-keys", api.users.gitSSHKeys)
	g.PUT("/api/users/:id/git-ssh-keys", api.users.gitSSHKeys)
	g.DELETE("/api/users/:id/git-ssh-keys/:keyID", api.users.gitSSHKeys)
	g.GET("/api/users/:id/git-http-credentials", api.users.gitHTTPCredentials)
	g.PUT("/api/users/:id/git-http-credentials", api.users.gitHTTPCredentials)
	g.DELETE("/api/users/:id/git-http-credentials/:credID", api.users.gitHTTPCredentials)
	g.POST("/api/users/:id/git-http-credentials/:credID/verify", api.users.verifyGitHTTPCredential)
	g.POST("/api/users/:id/cli-models/probe", api.users.probeCLIModels)
	g.Any("/api/users/:id", func(c *gin.Context) {
		c.JSON(http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
	})

	api.botIdentities = &botIdentityHandlers{deps: d, publicURL: api.notifications.service.PublicAddress}
	asst := &assistantHandlers{deps: d, runnerControls: runnerControls, sourceRoot: assistantSourceRoot(), notifications: api.notifications, identities: api.botIdentities, attachmentSweepWake: make(chan struct{}, 1), clarify: stream}
	api.squads.assistant = asst
	api.issues.assistant = asst
	e.SelectSOPSandbox = asst.selectSOPSandbox
	e.GenerateSOPWorkBranch = asst.generateSOPWorkBranch
	if schedulerEnabled() {
		d.schedule.StartAfter(bg.gate())
		if bg != nil {
			bg.scheduler = d.schedule
		}
	}
	api.runs.assistant = asst
	api.runners.assistant = asst
	api.schedule.assistant = asst
	api.notifications.service.GenerateReport = asst.generateSOPReport
	if api.notifications.service.Interactions != nil {
		api.notifications.service.Interactions.Generate = asst.generateBotReply
		api.notifications.service.Interactions.Action = asst.handleBotCardAction
		api.notifications.service.Interactions.NativeLogs = cleanBotNativeLogs
	}
	if flag.Lookup("test.v") == nil && notification.BotWorkersEnabled() {
		// Timers of chat clarifications (next round, pause, rerun).
		runAfterGate(bg.gate(), asst.startBotClarifyLoop)
	}
	api.botInteractions = &botInteractionHandlers{deps: d, notifications: api.notifications}
	g.GET("/api/notification-bots/:id/interactions", api.botInteractions.records)
	g.GET("/api/notification-bots/:id/tenant", api.notifications.tenant)
	g.POST("/api/notification-bots/:id/tenant/confirm", api.notifications.tenantConfirm)
	g.GET("/api/bot-interactions/pending", api.botInteractions.pending)
	g.POST("/api/bot-interactions/:interactionId/resend", api.botInteractions.act)
	g.POST("/api/bot-interactions/:interactionId/confirm", api.botInteractions.act)
	g.POST("/api/bot-interactions/:interactionId/push-resend", api.botInteractions.act)
	g.POST("/api/bot-bindings/claim", api.botIdentities.binding)
	g.POST("/api/bot-bindings/status", api.botIdentities.binding)
	g.GET("/api/bot-bindings", api.botIdentities.list)
	g.DELETE("/api/bot-bindings/:id", api.botIdentities.remove)
	g.GET("/api/bot-drafts/:id", asst.botDraft)
	g.POST("/api/bot-drafts/:id/confirm", asst.botDraft)
	g.POST("/api/bot-drafts/:id/cancel", asst.botDraft)
	g.POST("/api/assistant/chat", asst.chat)
	g.POST("/api/assistant/generations", asst.startGeneration)
	g.GET("/api/assistant/sessions/:id/generation", asst.generation)
	g.GET("/api/assistant/sessions/:id/generations/:generationId/diagnostics", asst.generationDiagnostics)
	g.POST("/api/assistant/sessions/:id/generation/cancel", asst.generation)
	g.POST("/api/assistant/sessions/:id/generation/steer", asst.steerGeneration)
	g.POST("/api/assistant/sessions/:id/proposals", asst.decideProposal)
	g.GET("/api/assistant/preferences", asst.preferences)
	g.PUT("/api/assistant/preferences", asst.preferences)
	g.GET("/api/assistant/preferences/skills", asst.bindableSkills)
	g.POST("/api/assistant/approval-review/probe", asst.probeApprovalReviewModels)
	g.GET("/api/assistant/models", asst.models)
	g.POST("/api/assistant/cli-install", asst.installCLI)
	g.GET("/api/assistant/cli-install", asst.cliInstallStatus)
	g.POST("/api/assistant/attachments", asst.uploadAttachment)
	g.GET("/api/assistant/attachments/:id", asst.downloadAttachment)
	g.GET("/api/assistant/references", asst.workbenchReferences)
	g.GET("/api/runs/:id/conversation", asst.runConversation)
	g.GET("/api/runs/:id/nodes/:nodeId/conversation", asst.runNodeConversation)
	g.POST("/api/runs/:id/nodes/:nodeId/conversation", asst.runNodeConversation)
	g.GET("/api/runs/:id/control", api.runs.runControl)
	g.POST("/api/assistant/sessions/:id/edit", asst.editSession)
	g.GET("/api/issues/:id/conversations", asst.issueConversations)
	g.PUT("/api/assistant/sessions/:id/issue", asst.sessionIssue)
	g.GET("/api/assistant/sessions", asst.listSessions)
	g.POST("/api/assistant/sessions/:id/archive", asst.archiveSession)
	g.POST("/api/assistant/sessions/:id/read", asst.markSessionRead)
	g.POST("/api/assistant/sessions/:id/fork", asst.forkSession)
	g.GET("/api/assistant/sessions/:id", asst.session)
	g.PUT("/api/assistant/sessions/:id/knowledge", asst.sessionKnowledge)
	g.PUT("/api/assistant/sessions/:id/title", asst.renameSession)
	g.PUT("/api/assistant/sessions/:id/sandbox", asst.sessionSandbox)
	g.PUT("/api/assistant/sessions/:id/project-credentials", asst.sessionProjectCredentials)
	g.PUT("/api/assistant/sessions/:id/mode", asst.sessionMode)
	g.GET("/api/assistant/sessions/:id/native-approvals", asst.nativeApprovals)
	g.POST("/api/assistant/sessions/:id/native-approvals/:approvalId", asst.nativeApprovals)
	g.PUT("/api/assistant/sessions/:id", asst.session)
	g.DELETE("/api/assistant/sessions/:id", asst.session)
	g.GET("/api/assistant/tasks", asst.listTasks)
	g.PUT("/api/assistant/tasks", asst.putTask)
	g.DELETE("/api/assistant/tasks/:id", asst.deleteTask)
	g.POST("/api/assistant/tasks/:id/run", asst.runTaskNow)
	prefetchAssistantModels()

	// --- catalog ---
	g.GET("/api/capabilities", api.capabilities)
	g.GET("/api/executor-models", api.catalog.executorModels)
	g.GET("/api/openapi.yaml", api.openAPI)
	g.GET("/api/bootstrap", api.bootstrap)
	g.GET("/api/business-domains", api.businessDomains.domains)
	g.PUT("/api/business-domains", api.businessDomains.domains)
	g.GET("/api/business-domain-report", api.businessDomains.report)
	g.PUT("/api/projects/:id/business-domain", api.projects.businessDomainAssignment)
	g.GET("/api/projects/:id/business-domain/history", api.projects.businessDomainAssignment)
	g.GET("/api/assistant/memories", api.memories.library)
	g.POST("/api/assistant/memories", api.memories.library)
	g.PUT("/api/assistant/memories/:memoryId", api.memories.library)
	g.DELETE("/api/assistant/memories/:memoryId", api.memories.library)
	g.GET("/api/plugins", api.plugins.versions)
	g.POST("/api/plugins", api.plugins.install)
	g.PUT("/api/plugins/:pluginId/versions/:version", api.plugins.grants)
	g.GET("/api/plugins/:pluginId/history", api.plugins.history)
	g.GET("/api/projects/:id/plugins", api.plugins.project)
	g.GET("/api/projects", api.projects.projects)
	g.PUT("/api/projects", api.projects.projects)
	g.POST("/api/projects", api.projects.projects)
	g.GET("/api/projects/:id", api.projects.project)
	g.POST("/api/projects/:id/asset-bundles/export", api.assetBundles.export)
	g.POST("/api/projects/:id/asset-bundles/preview", api.assetBundles.preview)
	g.POST("/api/projects/:id/asset-bundles/import", api.assetBundles.importAssets)
	g.GET("/api/projects/:id/overview", api.projects.overview)
	g.GET("/api/projects/:id/credentials", api.credentials.list)
	g.POST("/api/projects/:id/credentials", api.credentials.save)
	g.PUT("/api/projects/:id/credentials/:credentialId", api.credentials.save)
	g.DELETE("/api/projects/:id/credentials/:credentialId", api.credentials.delete)
	g.DELETE("/api/projects/:id", api.projects.deleteProject)
	g.POST("/api/projects/:id/restore", api.projects.restoreProject)
	g.POST("/api/projects/:id/join-requests", api.projects.createJoinRequest)
	g.GET("/api/project-join-requests", api.projects.joinRequests)
	g.POST("/api/project-join-requests/:id/approve", api.projects.approveJoinRequest)
	g.POST("/api/project-join-requests/:id/reject", api.projects.rejectJoinRequest)
	g.POST("/api/project-join-requests/:id/withdraw", api.projects.withdrawJoinRequest)
	g.GET("/api/repositories", api.catalog.repositories)
	g.POST("/api/repositories", api.catalog.repositories)
	g.PUT("/api/repositories", api.catalog.repositories)
	g.DELETE("/api/repositories", api.catalog.repositories)
	g.GET("/api/repositories/:id", api.catalog.repository)
	g.GET("/api/issues", api.issues.issues)
	g.PUT("/api/issues", api.issues.issues)
	g.POST("/api/issues", api.issues.issues)
	g.POST("/api/issues/import-tapd", api.issues.importTAPD)
	g.GET("/api/integrations", api.integrations.catalog)
	g.POST("/api/issues/jira/preview", api.issues.previewJira)
	g.POST("/api/issues/jira/import", api.issues.importJira)
	g.POST("/api/issues/gitlab/preview", api.issues.previewGitLab)
	g.POST("/api/issues/gitlab/import", api.issues.importGitLab)
	g.POST("/api/issues/:id/tracker-preview", api.issues.previewTrackerPush)
	g.POST("/api/issues/:id/tracker-push", api.issues.applyTrackerPush)
	// master(net/http) 的 /api/issues/<id> 子树对任意方法先做存在性检查
	//（404 JSON），再按 (子路径, method) 分派，不匹配的组合兜底 404 text。
	// gin 用 Any 注册 + handler 内方法分派复刻该语义。
	g.Any("/api/issues/:id", api.issues.issue)
	g.GET("/api/issues/:id/images/:imageId", api.issues.issue)
	g.Any("/api/issues/:id/attachments", api.issues.issue)
	g.Any("/api/issues/:id/attachments/:attachmentId", api.issues.issue)
	g.Any("/api/issues/:id/comments", api.issues.issue)
	g.GET("/api/issues/:id/squad", api.squads.squad)
	g.POST("/api/issues/:id/squad", api.squads.squad)
	g.POST("/api/issues/:id/starter-roles", api.issues.createStarterRoles)
	g.Any("/api/issues/:id/runs", api.issues.issue)
	g.Any("/api/issues/:id/clarification", api.issues.issue)
	g.Any("/api/issues/:id/chat-clarify", api.issues.issue)
	g.GET("/api/issues/:id/clarify-models", api.issues.issue)
	g.Any("/api/issues/:id/chat-clarify/cancel", api.issues.issue)
	g.Any("/api/issues/:id/reopen", api.issues.issue)
	g.Any("/api/issues/:id/close", api.issues.issue)
	g.Any("/api/issues/:id/resync-tapd", api.issues.issue)
	g.Any("/api/issues/:id/requirement", api.issues.issue)
	g.Any("/api/issues/:id/sops", api.issues.issue)
	g.Any("/api/issues/:id/dispatch", api.issues.issue)
	g.POST("/api/issues/:id/dispatch-preflight", api.issues.issue)
	g.POST("/api/issues/:id/loop-plan", api.issues.issue)
	rooms := &roomsHandlers{deps: d}
	g.GET("/api/rooms", rooms.rooms)
	g.POST("/api/rooms", rooms.rooms)
	g.GET("/api/rooms/:id", rooms.room)
	g.PATCH("/api/rooms/:id", rooms.room)
	g.GET("/api/rooms/:id/messages", rooms.messages)
	g.POST("/api/rooms/:id/messages", rooms.messages)
	g.POST("/api/rooms/:id/issues", rooms.createIssue)
	g.POST("/api/rooms/:id/decisions", rooms.decide)
	spaces := &spacesHandlers{deps: d, rooms: rooms}
	g.GET("/api/spaces", spaces.spaces)
	g.POST("/api/spaces", spaces.spaces)
	g.GET("/api/spaces/:id", spaces.space)
	g.PATCH("/api/spaces/:id", spaces.space)
	g.POST("/api/spaces/:id/requirement", spaces.requirement)
	g.GET("/api/spaces/:id/messages", spaces.messages)
	g.POST("/api/spaces/:id/messages", spaces.messages)
	g.GET("/api/spaces/:id/members", spaces.members)
	g.POST("/api/spaces/:id/members", spaces.members)
	g.DELETE("/api/spaces/:id/members", spaces.members)
	g.GET("/api/spaces/:id/threads", spaces.threads)
	g.POST("/api/spaces/:id/threads", spaces.threads)
	g.GET("/api/spaces/:id/artifacts", spaces.artifacts)
	g.POST("/api/spaces/:id/artifacts", spaces.artifacts)
	g.GET("/api/spaces/:id/artifacts/:artifactId", spaces.artifact)
	g.PUT("/api/spaces/:id/artifacts/:artifactId", spaces.artifact)
	g.DELETE("/api/spaces/:id/artifacts/:artifactId", spaces.artifact)
	g.GET("/api/spaces/:id/artifacts/:artifactId/raw", spaces.artifactRaw)
	g.GET("/api/spaces/:id/artifacts/:artifactId/revisions", spaces.artifactRevisions)
	g.GET("/api/spaces/:id/artifacts/:artifactId/revisions/:version", spaces.artifactRevisions)
	g.GET("/api/spaces/:id/catalog", spaces.catalog)
	g.GET("/api/spaces/:id/attachments/:attachmentId", spaces.attachment)
	g.GET("/api/spaces/:id/lanes", spaces.laneList)
	g.GET("/api/spaces/:id/lanes/:runId", spaces.lane)
	g.POST("/api/spaces/:id/sops", spaces.startSOPs)
	g.POST("/api/spaces/:id/decisions", rooms.decide)
	g.POST("/api/spaces/:id/flows", spaces.saveFlow)
	g.GET("/api/spaces/:id/usage", spaces.usage)
	g.POST("/api/chat-clarify", api.stream.chatClarify)
	g.GET("/api/chat-clarify", api.stream.attachChatClarify)
	g.POST("/api/chat-clarify/cancel", api.stream.chatClarifyCancel)
	g.GET("/api/tasks", api.tasks.tasks)
	g.GET("/api/tasks/:id", api.tasks.task)
	g.GET("/api/agents", api.catalog.agents)
	g.PUT("/api/agents", api.catalog.agents)
	g.GET("/api/agents/:id", api.catalog.agent)
	g.DELETE("/api/agents/:id", api.catalog.agent)
	g.GET("/api/agents/:id/revisions", api.catalog.agent)
	g.GET("/api/agents/:id/revisions/:rev", api.catalog.agent)
	g.POST("/api/agents/:id/revisions/:rev/restore", api.catalog.agent)
	g.POST("/api/agents/:id/clone", api.catalog.agent)
	g.GET("/api/rules", api.catalog.rules)
	g.PUT("/api/rules", api.catalog.rules)
	g.DELETE("/api/rules", api.catalog.rules)
	g.GET("/api/skills", api.catalog.skills)
	g.PUT("/api/skills", api.catalog.skills)
	g.DELETE("/api/skills", api.catalog.skills)
	g.POST("/api/skills/:id/files", api.catalog.skillFiles)
	g.GET("/api/skills/:id/files/*path", api.catalog.skillFile)
	g.DELETE("/api/skills/:id/files/*path", api.catalog.skillFile)
	g.GET("/api/mcp-servers", api.mcp.mcpServers)
	g.PUT("/api/mcp-servers", api.mcp.mcpServers)
	g.DELETE("/api/mcp-servers", api.mcp.mcpServers)
	g.POST("/api/mcp-servers/import", api.mcp.mcpImport)
	g.POST("/api/mcp-servers/:id/probe", api.mcp.probeMCPServer)
	g.POST("/api/mcp-servers/:id/files", api.mcp.mcpFiles)
	g.GET("/api/mcp-servers/:id/files/*path", api.mcp.mcpFile)
	g.DELETE("/api/mcp-servers/:id/files/*path", api.mcp.mcpFile)
	g.POST("/api/mcp-servers/custom", api.market.mcpCustomInstall)
	g.GET("/api/mcp-market", api.market.mcpMarket)
	g.POST("/api/mcp-market/install", api.market.mcpMarketInstall)
	g.GET("/api/skillhub/skills", api.skillhub.list)
	g.GET("/api/skillhub/categories", api.skillhub.categories)
	g.GET("/api/skillhub/skills/:slug", api.skillhub.detail)
	g.GET("/api/skillhub/skills/:slug/versions", api.skillhub.versions)
	g.GET("/api/skillhub/skills/:slug/files", api.skillhub.files)
	g.GET("/api/skillhub/skills/:slug/file", api.skillhub.file)
	g.GET("/api/skillhub/skills/:slug/evaluation", api.skillhub.evaluation)
	g.POST("/api/skillhub/install", api.skillhub.install)
	g.POST("/api/skillhub/update", api.skillhub.update)
	g.GET("/api/executors", api.catalog.executors)
	g.GET("/api/sandboxes", api.catalog.sandboxes)
	g.PUT("/api/sandboxes", api.catalog.sandboxes)
	g.DELETE("/api/sandboxes", api.catalog.sandboxes)
	g.GET("/api/workflows", api.catalog.workflows)
	g.PUT("/api/workflows", api.catalog.workflows)
	g.GET("/api/workflows/:id", api.catalog.workflow)
	g.DELETE("/api/workflows/:id", api.catalog.workflow)
	g.GET("/api/workflows/:id/revisions", api.catalog.workflow)
	g.GET("/api/workflows/:id/revisions/:rev", api.catalog.workflow)
	g.POST("/api/workflows/:id/revisions/:rev/restore", api.catalog.workflow)
	g.POST("/api/workflows/:id/publish", api.catalog.workflow)
	g.GET("/api/workflows/:id/agents", api.catalog.workflow)
	g.PUT("/api/workflows/:id/agents", api.catalog.workflow)
	g.GET("/api/workflows/:id/executor-requirements", api.catalog.workflow)
	g.POST("/api/workflows/:id/clone", api.catalog.workflow)
	g.GET("/api/workflow-metrics", api.runs.workflowMetrics)
	g.POST(insightIngestPath, api.insights.ingest)
	g.GET("/api/insights/v1/sources", api.insights.sources)
	g.POST("/api/insights/v1/sources", api.insights.sources)
	g.DELETE("/api/insights/v1/sources/:id", api.insights.revokeSource)
	g.GET("/api/analytics", api.runs.analytics)
	g.GET("/api/observability/spec", api.observabilitySpec)
	g.POST("/api/otel/*path", api.otel)

	// --- asset evolution（进化中心）---
	registerEvolutionRoutes(g, api.evolution)

	// --- knowledge connectors (per-user read-only sources) ---
	g.GET("/api/knowledge/connector-types", api.know.connectorTypes)
	g.GET("/api/knowledge/connectors", api.know.listConnectors)
	g.POST("/api/knowledge/connectors", api.know.createConnector)
	g.POST("/api/knowledge/connectors/check", api.know.checkConnector)
	g.GET("/api/knowledge/connectors/:id", api.know.getConnector)
	g.PUT("/api/knowledge/connectors/:id", api.know.updateConnector)
	g.DELETE("/api/knowledge/connectors/:id", api.know.deleteConnector)
	g.POST("/api/knowledge/connectors/:id/check", api.know.checkConnectorByID)
	g.GET("/api/knowledge/connectors/:id/sources", api.know.connectorSources)
	g.POST("/api/knowledge/reference-check", api.know.checkReferences)
	g.GET("/api/knowledge/reference-options", api.know.referenceOptions)
	g.GET("/api/knowledge/usage", api.know.getUsage)
	g.GET("/api/knowledge/usage/events", api.know.listUsageEvents)
	g.DELETE("/api/knowledge/usage", api.know.resetUsage)
	g.GET("/api/knowledge/oauth/presets", api.know.oauthPresets)
	g.POST("/api/knowledge/oauth/:type/authorize", api.know.oauthAuthorize)
	g.GET("/api/knowledge/oauth/callback", api.know.oauthCallback)
	g.GET("/api/knowledge/oauth/:type/callback", api.know.oauthCallback)

	// --- legacy platform knowledge compatibility ---
	// TODO(knowledge-legacy-compat): 保留旧版平台级知识库与沉淀审核队列路由以兼容历史
	// 调用方与上游 E2E 用例；待外部调用方及 E2E 全部迁移至个人知识连接器后移除。
	g.GET("/api/knowledge/settings", api.know.legacySettings)
	g.PUT("/api/knowledge/settings", api.know.legacySettings)
	g.POST("/api/knowledge/check", api.know.legacyCheck)
	g.GET("/api/knowledge/sources", api.know.legacySources)
	g.POST("/api/knowledge/search", api.know.legacySearch)
	g.GET("/api/knowledge/document", api.know.legacyDocument)
	g.GET("/api/knowledge/candidates", api.know.legacyCandidates)
	g.GET("/api/knowledge/submissions", api.know.legacySubmissions)
	g.POST("/api/knowledge/submissions", api.know.legacySubmissions)
	g.GET("/api/knowledge/submissions/:id", api.know.legacySubmission)
	g.PUT("/api/knowledge/submissions/:id", api.know.legacySubmission)
	g.DELETE("/api/knowledge/submissions/:id", api.know.legacySubmission)
	g.POST("/api/knowledge/submissions/:id/publish", api.know.legacyPublish)
	g.POST("/api/knowledge/submissions/:id/reject", api.know.legacyReject)

	// --- runs ---
	g.GET("/api/approvals/badge", api.runs.approvalBadge)
	g.GET("/api/runs", api.runs.runs)
	g.POST("/api/runs", api.runs.runs)
	g.POST("/api/runs/preflight", api.runs.runs)
	g.GET("/api/runs/:id", api.runs.run)
	g.GET("/api/runs/:id/wait", api.runs.waitRun)
	g.DELETE("/api/runs/:id", api.runs.run)
	g.GET("/api/runs/:id/telemetry", api.runs.run)
	g.GET("/api/runs/:id/logs", api.runs.run)
	g.GET("/api/runs/:id/logs.txt", api.runs.run)
	g.POST("/api/runs/:id/workspace/takeover", api.runs.workspaceTakeover)
	g.POST("/api/runs/:id/workspace/release", api.runs.workspaceRelease)
	g.POST("/api/runs/:id/workspace/restore", api.runs.workspaceRestore)
	g.GET("/api/runs/:id/workspace/restore", api.runs.workspaceRestoreStatus)
	g.GET("/api/runs/:id/workspace/preparation", api.runs.workspacePreparation)
	g.POST("/api/runs/:id/workspace/preparation", api.runs.workspacePreparation)
	g.POST("/api/runs/:id/workspace/use", api.runs.workspaceActivity)
	g.PUT("/api/runs/:id/workspace/file", api.runs.workspaceWrite)
	g.POST("/api/runs/:id/workspace/terminal", api.runs.workspaceTerminal)
	g.POST("/api/runs/:id/browser", api.browser.browser)
	g.GET("/api/runs/:id/browser/stream", api.browser.stream)
	g.GET("/api/runs/:id/workspace", api.runs.runWorkspace)
	g.GET("/api/runs/:id/workspace/tree", api.runs.runWorkspace)
	g.GET("/api/runs/:id/workspace/file", api.runs.runWorkspace)
	g.GET("/api/runs/:id/workspace/log", api.runs.runWorkspace)
	g.GET("/api/runs/:id/workspace/commit", api.runs.runWorkspace)
	g.GET("/api/runs/:id/workspace/diff", api.runs.runWorkspace)
	g.GET("/api/runs/:id/workspace/search", api.runs.runWorkspace)
	g.POST("/api/runs/:id/signals", api.runs.run)
	g.GET("/api/runs/:id/artifacts/:name", api.runs.run)
	g.POST("/api/runs/:id/approve", api.runs.run)
	g.POST("/api/runs/:id/reject", api.runs.run)
	g.POST("/api/runs/:id/retry", api.runs.run)
	g.POST("/api/runs/:id/decline-retry", api.runs.run)
	g.POST("/api/runs/:id/cancel", api.runs.run)
	g.POST("/api/runs/:id/pause", api.runs.run)
	g.POST("/api/runs/:id/resume", api.runs.run)
	g.POST("/api/runs/:id/refresh-sop", api.runs.run)
	g.POST("/api/runs/:id/pass", api.runs.run)
	g.POST("/api/runs/:id/eval", api.runs.startRunEval)
	g.GET("/api/runs/:id/eval", api.runs.getRunEval)
	g.GET("/api/runs/:id/evals", api.runs.listRunEvals)
	g.GET("/api/runs/:id/eval/stream", api.runs.streamRunEval)
	g.POST("/api/runs/:id/eval/apply", api.runs.applyRunEval)
	g.GET("/api/runs/:id/preview", api.previews.runPreview)
	g.GET("/api/runs/:id/preview/download", api.previews.downloadRunPreview)
	g.PUT("/api/runs/:id/preview/backend", api.previews.updatePreviewBackend)
	g.PUT("/api/runs/:id/preview/sites/:site/backend", api.previews.updatePreviewBackend)
	g.POST("/api/runs/:id/preview/session", api.previews.runPreviewSession)
	g.DELETE("/api/runs/:id/preview/session/:sid", api.previews.deletePreviewSession)
	g.DELETE("/api/runs/:id/preview", api.previews.deletePreview)
	g.GET("/api/runs/:id/stream", api.stream.streamRun)

	// --- sync & schedule ---
	g.GET("/api/sync/config", api.syncAPI.syncConfig)
	g.PUT("/api/sync/config", api.syncAPI.syncConfig)
	g.POST("/api/sync/config", api.syncAPI.syncConfig)
	g.POST("/api/sync/now", api.syncAPI.syncNow)
	g.GET("/api/sync/logs", api.syncAPI.syncLogs)
	g.GET("/api/sync/status", api.syncAPI.syncStatus)
	g.POST("/api/sync/create", api.syncAPI.syncCreate)
	g.GET("/api/shared-schedule-tasks", api.schedule.sharedScheduleTasks)
	g.GET("/api/shared-schedule-tasks/:id/versions", api.schedule.sharedScheduleVersions)
	g.GET("/api/schedule-jobs/:id/publish-preview", api.schedule.previewPublishSharedSchedule)
	g.POST("/api/schedule-jobs/:id/publish", api.schedule.publishSharedSchedule)
	g.GET("/api/schedule-jobs", api.schedule.scheduleJobs)
	g.GET("/api/schedule-jobs/cron-preview", api.schedule.previewScheduleCron)
	g.PUT("/api/schedule-jobs", api.schedule.scheduleJobs)
	g.POST("/api/schedule-jobs", api.schedule.scheduleJobs)
	// master 子树语义：非 DELETE（或 DELETE 之外的方法）落到 handler 末尾
	// http.NotFound（404 text），由 handler 内方法分派实现。
	g.Any("/api/schedule-jobs/:id", api.schedule.scheduleJob)
	g.POST("/api/schedule-jobs/:id/run", api.schedule.scheduleJobRun)
	g.POST("/api/schedule-jobs/:id/enabled", api.schedule.scheduleJobEnabled)
	g.GET("/api/schedule-job-executions", api.schedule.scheduleJobExecutions)
	g.GET("/api/schedule-job-executions/dashboard", api.schedule.scheduleJobExecutionDashboard)

	// --- runner management plane ---
	g.GET("/api/runners", api.runners.runners)
	g.GET("/api/runners/resources", api.runners.executionResources)
	g.POST("/api/runners/opensandbox/attachment", api.runners.openSandboxAttachment)
	g.POST("/api/runners/register", api.runners.runnerRegister)
	g.POST("/api/runners/deregister", api.runners.runnerDeregister)
	g.POST("/api/runners/disconnect", api.runners.runnerDisconnect)
	g.POST("/api/runners/bind-codes", api.runners.issueRunnerBindCode)
	g.GET("/api/runners/default", api.runners.runnerDefault)
	g.PUT("/api/runners/default", api.runners.runnerDefaultSet)
	g.DELETE("/api/runners/:id", api.runners.runnerRemove)
	g.PUT("/api/runners/:id/name", api.runners.runnerNameSet)
	g.PUT("/api/runners/platform/run-limit", api.runners.platformRunnerRunLimitSet)
	g.PUT("/api/runners/platform/privileged-sandbox", api.runners.platformRunnerPrivilegedSandboxSet)
	g.PUT("/api/runners/:id/run-limit", api.runners.runnerRunLimitSet)
	g.PUT("/api/runners/:id/privileged-sandbox", api.runners.runnerPrivilegedSandboxSet)
	g.PUT("/api/runners/:id/shared-projects", api.runners.runnerSharedProjectsSet)
	g.GET("/api/runners/:id/maintenance", api.runners.runnerMaintenance)
	g.POST("/api/runners/:id/maintenance", api.runners.runnerMaintenance)
	g.GET("/api/runners/resource-machines", api.runners.resourceMachines)
	g.GET("/api/runners/:id/resources", api.runners.runnerResources)
	g.POST("/api/runners/:id/resources", api.runners.runnerResources)
	g.GET("/api/runners/:id/workspace-root", api.runners.runnerWorkspaceRoot)
	g.PUT("/api/runners/:id/workspace-root", api.runners.runnerWorkspaceRoot)
	g.POST("/api/runners/:id/models/probe", api.runners.probeRunnerModels)
	g.PUT("/api/runners/:id/models", api.runners.saveRunnerLoginModels)
	g.POST("/api/runners/heartbeat", api.runners.runnerHeartbeat)
	g.GET("/api/runners/tasks", api.runners.runnerTasksCollection)
	g.POST("/api/runners/tasks", api.runners.runnerTasksCollection)
	g.POST("/api/runners/tasks/claim", api.runners.runnerTaskClaim)
	g.GET("/api/runners/tasks/:id", api.runners.runnerTaskGet)
	g.POST("/api/runners/tasks/:id/cancel", api.runners.runnerTaskCancel)
	g.POST("/api/runners/tasks/:id/start", api.runners.runnerTaskStart)
	g.POST("/api/runners/tasks/:id/lease/renew", api.runners.runnerTaskLeaseRenew)
	g.GET("/api/runners/tasks/:id/events", api.runners.runnerTaskEventsOut)
	g.POST("/api/runners/tasks/:id/events", api.runners.runnerTaskEventsIngest)
	g.POST("/api/runners/tasks/:id/complete", api.runners.runnerTaskComplete)
	g.PUT("/api/runners/tasks/:id/output-file", api.runners.runnerTaskOutputFile)
	g.GET("/api/runners/tasks/:id/input-file", api.runners.runnerTaskInputFile)
	g.GET("/api/runners/tasks/:id/control", api.runners.runnerTaskControl)
	g.PUT("/api/runners/runtimes", api.runners.runnerRuntimeStatus)
	g.POST("/api/runners/runtimes", api.runners.runnerRuntimeStatus)
	g.POST("/api/runners/runtimes/test", api.runners.runnerRuntimeTest)

	// Machine plane: this prefix is safe to exempt from gateway interactive
	// login. Public install assets are read-only; daemon APIs authenticate with
	// one-time bind codes or runner session tokens instead of a user identity.
	g.GET("/runners/install.sh", serveBindCLIScript)
	g.GET("/runners/agentflow-runner", serveRunnerBinary)
	g.GET("/runners/agentflow-gate-mcp", serveGateMCPBinary)
	g.GET("/runners/health", api.health)
	g.GET("/runners/connect", api.runners.runnerControlConnect)
	g.GET(preview.RunnerTunnelPath, api.runners.runnerPreviewConnect)
	g.POST("/runners/register", api.runners.runnerRegister)
	g.POST("/runners/deregister", api.runners.runnerDeregister)
	g.POST("/runners/disconnect", api.runners.runnerDisconnect)
	g.POST("/runners/heartbeat", api.runners.runnerHeartbeat)
	g.GET("/runners/privileged-sandbox", api.runners.runnerPrivilegedSandboxSetting)
	g.POST("/runners/tasks/claim", api.runners.runnerTaskClaim)
	g.POST("/runners/tasks/:id/start", api.runners.runnerTaskStart)
	g.POST("/runners/tasks/:id/lease/renew", api.runners.runnerTaskLeaseRenew)
	g.POST("/runners/tasks/:id/events", api.runners.runnerTaskEventsIngest)
	g.POST("/runners/tasks/:id/complete", api.runners.runnerTaskComplete)
	g.PUT("/runners/tasks/:id/output-file", api.runners.runnerTaskOutputFile)
	g.GET("/runners/tasks/:id/input-file", api.runners.runnerTaskInputFile)
	g.GET("/runners/tasks/:id/control", api.runners.runnerTaskControl)
	g.Any(knowledge.ProxyPath, api.know.proxyMCP)
	g.PUT("/runners/previews/:previewId/content", api.runners.runnerPreviewContent)
	g.POST("/runners/previews/:previewId/complete", api.runners.runnerPreviewComplete)
	g.GET("/deploy/bind-cli.sh", serveBindCLIScript)
	g.GET("/deploy/agentflow-runner", serveRunnerBinary)
	g.GET("/deploy/agentflow-gate-mcp", serveGateMCPBinary)
	mcpHandler := mcpserver.New(assistantDraftInvoker{next: mcpserver.LocalInvoker{Handler: g}, asst: asst}).HTTPHandler()
	g.Any("/mcp", func(c *gin.Context) {
		ctx := withConversationSession(c.Request.Context(), c.GetHeader(chatSessionHeader))
		mcpHandler.ServeHTTP(c.Writer, c.Request.WithContext(ctx))
	})
	g.POST("/internal/workspace-checkpoint", func(c *gin.Context) { e.HandleWorkspaceCheckpoint(c.Writer, c.Request) })
	g.POST(runnerWorkspaceRelayPath, handleRunnerWorkspaceRelay(e, runnerControls))
	g.POST("/internal/agent-tools/:token/mcp", api.handleAgentToolMCP)
	g.DELETE("/internal/agent-tools/:token/mcp", api.handleAgentToolMCP)
	asst.api = g
	d.api = g
	if d.schedule != nil {
		d.schedule.SetAssistantPrep(asst.prepareScheduleJob)
		d.schedule.SetAssistantSessionPrep(asst.runScheduleJobPromptResult)
	}
	static, _ := fs.Sub(webassets.Files, ".")
	studio := studioFileServer(static)
	g.NoRoute(func(c *gin.Context) {
		// master(net/http ServeMux 前缀挂载) 时代每个实体同时注册了
		// "/api/<entity>" 与 "/api/<entity>/" 两个模式，子树 handler 对
		// 空/多段 id 的返回不一致（405 JSON / 404 text / 401 JSON）。gin
		// 的精确路由会把这类请求全部交给 NoRoute，这里按 master 的
		// handler 语义复刻，保证行为等价。
		if masterTrailingSlashCompat(c, api) {
			return
		}
		// gin 预置 NoRoute 状态码为 404；studioFileServer 的 index 分支只写
		// body 不显式 WriteHeader，会继承该 404。先显式置 200，静态文件
		// 缺失时 FileServer 仍会以显式 WriteHeader(404) 覆盖。
		c.Status(http.StatusOK)
		studio.ServeHTTP(c.Writer, c.Request)
	})
	if startBackground != nil {
		startBackground(asst, api.runs)
	}
	return g
}

func schedulerEnabled() bool {
	raw := strings.TrimSpace(os.Getenv("AGENTFLOW_SCHEDULER_ENABLED"))
	if raw == "" {
		return true
	}
	enabled, err := strconv.ParseBool(raw)
	return err != nil || enabled
}

// serveBindCLIScript serves the machine-facing bind-cli installer so onboarding
// is a single copy-pasted curl command (个人 → 执行器 页面).
func serveBindCLIScript(c *gin.Context) {
	script := deployassets.BindCLIScript()
	if len(script) == 0 {
		c.Status(http.StatusNotFound)
		return
	}
	c.Header("Content-Type", "text/x-shellscript; charset=utf-8")
	c.Header("Cache-Control", "no-store")
	_, _ = c.Writer.Write(script)
}

func (s *Server) health(c *gin.Context) {
	if c.Query("ready") == "1" {
		s.ready(c)
		return
	}
	c.JSON(http.StatusOK, map[string]any{"status": "ok", "role": "api", "pid": os.Getpid()})
}

func (s *Server) ready(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if s.repo != nil {
		db, err := s.repo.DB.DB()
		if err == nil {
			ctx, cancel := context.WithTimeout(c.Request.Context(), time.Second)
			defer cancel()
			if db.PingContext(ctx) == nil {
				c.JSON(http.StatusOK, gin.H{"status": "ready"})
				return
			}
		}
	}
	c.JSON(http.StatusServiceUnavailable, gin.H{"status": "unavailable"})
}

func (s *Server) capabilities(c *gin.Context) {
	c.JSON(http.StatusOK, map[string]any{
		"operations": application.PublicOperations(),
		"mcp": map[string]any{
			"streamableHttp": "/mcp",
			"stdioCommand":   "agentflow-mcp",
		},
	})
}

func (s *Server) openAPI(c *gin.Context) {
	c.Header("Content-Type", "application/yaml; charset=utf-8")
	c.Header("Cache-Control", "public, max-age=300")
	c.Status(http.StatusOK)
	_, _ = c.Writer.Write(apidocs.OpenAPI)
}

func (s *Server) bootstrap(c *gin.Context) {
	var projects []domain.Project
	var repositories []domain.Repository
	var agents []domain.AgentDefinition
	var rules []domain.RuleDefinition
	var skills []domain.SkillDefinition
	var mcpServers []domain.MCPServerDefinition
	var executors []domain.ExecutorDefinition
	var sandboxes []domain.SandboxProfile
	var workflows []domain.WorkflowDefinition
	var syncConfig domain.SyncConfig
	var scheduleJobs []domain.ScheduleJob
	var users []domain.User
	var allowedProjects map[string]bool
	var restricted bool
	var load stdsync.WaitGroup
	load.Add(11)
	go func() {
		defer load.Done()
		projects = s.repo.Projects()
		if authRequired() && !s.isPlatformAdmin(c.Request) {
			if user, ok := s.requestUser(c.Request, true); ok && user != nil {
				restricted = true
				allowedProjects = memberProjectIDs(user.ID, projects)
			}
		}
		repositories = s.repo.VisibleRepositories(allowedProjects, restricted)
	}()
	go func() { defer load.Done(); agents = s.repo.Agents() }()
	go func() { defer load.Done(); rules = s.repo.Rules() }()
	go func() { defer load.Done(); skills = s.repo.Skills() }()
	go func() { defer load.Done(); mcpServers = s.repo.MCPServers() }()
	go func() { defer load.Done(); executors = repo.BuiltInExecutors() }()
	go func() { defer load.Done(); sandboxes = s.repo.Sandboxes() }()
	go func() { defer load.Done(); workflows = s.repo.Workflows() }()
	go func() { defer load.Done(); syncConfig = s.repo.SyncConfig() }()
	go func() {
		defer load.Done()
		scheduleJobs = s.schedule.visibleScheduleJobs(c.Request, s.repo.ScheduleJobs())
	}()
	go func() { defer load.Done(); users = s.repo.Users() }()
	load.Wait()
	businessDomains, err := s.repo.BusinessDomains()
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{
			"error": locale.Request(c.Request).Text(
				"服务暂时不可用，无法连接数据库，请稍后重试",
				"Service temporarily unavailable: database unreachable. Please try again later.",
			),
		})
		return
	}
	var currentUserID int64
	if current, ok := s.requestUser(c.Request, true); ok {
		currentUserID = current.ID
	}
	var assistantDefaults domain.AssistantDefaults
	for _, user := range users {
		if user.ID == currentUserID {
			assistantDefaults = user.AssistantDefaults
			break
		}
	}
	catalogProjects := projects
	if restricted {
		projects = make([]domain.Project, 0, len(catalogProjects))
		for _, p := range catalogProjects {
			if allowedProjects[p.ID] {
				projects = append(projects, p)
			}
		}
		visibleWorkflows := make([]domain.WorkflowDefinition, 0, len(workflows))
		for _, wf := range workflows {
			if s.workflowVisible(wf, allowedProjects, true) {
				visibleWorkflows = append(visibleWorkflows, wf)
			}
		}
		workflows = visibleWorkflows
	}
	mcpServers = domain.PublicMCPServers(withMarketIcons(visibleMCPServersForUser(mcpServers, currentUserID, allowedProjects)))
	sharedModels := s.repo.SharedCodeBuddyModels()
	sponsoredModel := ""
	if len(sharedModels) > 0 {
		sponsoredModel = sharedModels[0]
	}
	lang := locale.Request(c.Request)
	c.JSON(200, map[string]any{
		"businessDomains": businessDomains, "projects": domain.PublicProjects(projects), "repositories": domain.PublicRepositories(repositories),
		"agents": catalogAgents(agents, lang), "rules": rules, "skills": skills, "mcpServers": mcpServers,
		"executors": executors, "sandboxes": sandboxes,
		"workflows": workflowCatalogEntries(workflows, catalogProjects, lang), "syncConfig": syncConfig, "scheduleJobs": scheduleJobs, "schedulerEnabled": schedulerEnabled(),
		"users":        domain.PublicUsers(users),
		"storage":      s.repo.StorageInfo(),
		"capabilities": map[string]bool{"docker": runtime.DockerReady()},
		// Set when users without their own CodeBuddy API Key can still chat
		// and run LOOPs on the platform's shared key, limited to these models
		// (sponsoredModel is the default).
		"sponsoredModel":    sponsoredModel,
		"sponsoredModels":   sharedModels,
		"assistantDefaults": assistantDefaults,
		"gongfengHost":      config.GongfengHost(),
	})
}

func (s *Server) observabilitySpec(c *gin.Context) {
	c.JSON(200, runtime.ObservabilitySpec())
}

func (s *Server) otel(c *gin.Context) {
	if !strings.HasSuffix(strings.TrimRight(c.Param("path"), "/"), "/v1/traces") {
		http.NotFound(c.Writer, c.Request)
		return
	}
	if !isLoopbackAddr(c.Request.RemoteAddr) {
		c.JSON(http.StatusForbidden, map[string]string{"error": "otel collector is loopback-only"})
		return
	}
	body := io.Reader(c.Request.Body)
	if strings.EqualFold(c.GetHeader("Content-Encoding"), "gzip") {
		gz, err := gzip.NewReader(c.Request.Body)
		if err != nil {
			c.JSON(400, map[string]string{"error": "invalid gzip body"})
			return
		}
		defer gz.Close()
		body = gz
	}
	raw, err := io.ReadAll(io.LimitReader(body, 16<<20))
	if err != nil {
		c.JSON(400, map[string]string{"error": "read otlp body"})
		return
	}
	accepted := s.engine.IngestOTLPTraces(observability.ParseOTLPTraces(raw))
	_ = accepted
	c.JSON(200, map[string]any{})
}

func isLoopbackAddr(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isBuiltInTemplateAgent(agent domain.AgentDefinition) bool {
	// Only the platform-owned baseline align role lives in the agents table as a
	// built-in catalog role; project roles may choose any ID including "generic-*".
	projectID := strings.TrimSpace(agent.ProjectID)
	return agent.ID == domain.BaselineAlignAgentID && (projectID == "" || projectID == "platform")
}

func catalogAgents(agents []domain.AgentDefinition, languages ...locale.Language) []domain.AgentDefinition {
	var lang locale.Language
	if len(languages) > 0 {
		lang = languages[0]
	}
	out := make([]domain.AgentDefinition, len(agents))
	for i, agent := range agents {
		if lang == locale.English && isBuiltInTemplateAgent(agent) {
			agent = agent.LocalizedTemplateRole(lang)
		}
		out[i] = domain.AgentDefinition{
			ID: agent.ID, Name: agent.Name, Version: agent.Version, ProjectID: agent.ProjectID, Shared: agent.Shared,
			Description:     clipRunText(agent.Description, 160),
			ExecutorID:      agent.ExecutorID,
			Model:           agent.Model,
			Effort:          agent.Effort,
			Skills:          agent.Skills,
			Rules:           agent.Rules,
			MCPServers:      agent.MCPServers,
			PlatformMCP:     agent.PlatformMCP,
			KnowledgeBase:   agent.KnowledgeBase,
			ArtifactOutputs: agent.ArtifactOutputs,
			Verification:    agent.Verification,
			Loop:            domain.AgentLoopPolicy{Enabled: agent.Loop.Enabled, MaxIterations: agent.Loop.MaxIterations, OnExhausted: agent.Loop.OnExhausted},
			UpdatedAt:       agent.UpdatedAt,
		}
	}
	return out
}

// logging 记录每个 HTTP 请求（method/path/status/bytes/耗时），用于排查上传等问题。
func logging() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Printf("[HTTP] %s %s -> %d (%d bytes, %s)",
			c.Request.Method, redactAgentToolPath(c.Request.URL.Path),
			c.Writer.Status(), c.Writer.Size(), time.Since(start).Truncate(time.Millisecond))
	}
}

// basicAuth 挂 runner 外网访问的 Basic 鉴权。
func basicAuth(user, pass string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// The runner machine plane has its own bind/session authentication and
		// must remain usable behind a gateway login or preview Basic Auth.
		if c.Request.URL.Path == insightIngestPath || strings.HasPrefix(c.Request.URL.Path, "/runners/") || strings.HasPrefix(c.Request.URL.Path, "/internal/agent-tools/") {
			c.Next()
			return
		}
		gotUser, gotPass, ok := c.Request.BasicAuth()
		userOK := subtle.ConstantTimeCompare([]byte(gotUser), []byte(user)) == 1
		passOK := subtle.ConstantTimeCompare([]byte(gotPass), []byte(pass)) == 1
		if !ok || !userOK || !passOK {
			if strings.HasPrefix(c.Request.URL.Path, "/api/otel/") && isLoopbackAddr(c.Request.RemoteAddr) {
				c.Next()
				return
			}
			c.Header("WWW-Authenticate", `Basic realm="AgentFlow"`)
			c.JSON(http.StatusUnauthorized, map[string]string{"error": "authentication required"})
			c.Abort()
			return
		}
		c.Next()
	}
}
