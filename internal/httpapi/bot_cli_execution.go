package httpapi

import (
	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const botNativeScopeRunner = repo.BotNativeScopeRunner

type botCLIOrigin struct{ ConfigID, ProjectID, ConversationID, BotSessionID, InteractionID string }
type botCLIExecutionFactory func(context.Context, botExecutionPlan, botCLIOrigin, *AgentToolSession, string) (*botCLIExecution, error)
type botCLIExecution struct {
	runMu           sync.Mutex
	h               *assistantHandlers
	plan            botExecutionPlan
	session         *AgentToolSession
	root, sessionID string
	ownsRoot        bool
	tracker         *botNativeTracker
}

func (h *assistantHandlers) newBotCLIExecution(ctx context.Context, plan botExecutionPlan, origin botCLIOrigin, session *AgentToolSession, root string) (*botCLIExecution, error) {
	if plan.UserID <= 0 || plan.ProjectID == "" || origin.ProjectID != plan.ProjectID || origin.ConfigID == "" {
		return nil, fmt.Errorf("Bot 执行身份或项目不匹配")
	}
	user, ok := h.repo.User(plan.UserID)
	if !ok {
		return nil, fmt.Errorf("绑定的平台账号不可用")
	}
	if session == nil {
		session = &AgentToolSession{UserID: user.ID, User: user, ProjectID: plan.ProjectID, RuntimeMode: domain.AssistantModePlatform}
	}
	if session.UserID != user.ID || session.ProjectID != plan.ProjectID {
		return nil, fmt.Errorf("Bot 工具会话身份不匹配")
	}
	id := newAssistantSessionID()
	scope, key := botNativeScopeHome, ""
	ownsRoot := false
	if plan.RunnerLogin {
		session.ExecutionRunnerID = plan.RunnerID

		session.runnerLogin, session.transient, session.retainTransient = true, true, true
		sum := sha256.Sum256([]byte(fmt.Sprintf("%d/%s", user.ID, id)))
		key = hex.EncodeToString(sum[:])
		session.processSessionKey = key
		scope = botNativeScopeRunner
		if root == "" {
			root = filepath.Join(assistantSessionRoot(user.ID), "bot-cli", key)
			ownsRoot = true
		}
	} else if root == "" {
		root = assistantSessionRoot(user.ID)
	}
	if ownsRoot {
		if err := runtime.EnsureConversationRootAt(assistantSessionBase(), filepath.Join(fmt.Sprint(user.ID), "bot-cli", key)); err != nil {
			return nil, err
		}
	} else if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	engine, _ := assistantModelEngine(plan.Model)
	tracker := &botNativeTracker{store: h.repo, in: repo.BotNativeSession{
		ConfigID: origin.ConfigID, ProjectID: origin.ProjectID, UserID: user.ID, ConversationID: origin.ConversationID,
		BotSessionID: origin.BotSessionID, InteractionID: origin.InteractionID, Engine: engine, RequestedSessionID: id,
		StorageScope: scope, RunnerID: plan.RunnerID, RunnerSessionKey: key,
	}}
	return &botCLIExecution{h: h, plan: plan, session: session, root: root, sessionID: id, ownsRoot: ownsRoot, tracker: tracker}, nil
}

// Close removes only API-side generated assets. The Runner's isolated native
// journal remains addressable by the durable mapping until retention expires.
func (e *botCLIExecution) Close() {
	if e.ownsRoot {
		_ = removeBotCLIAssets(e.plan.UserID, e.tracker.in.RunnerSessionKey)
	}
}

func (e *botCLIExecution) Run(ctx context.Context, req assistantCLIRequest, user domain.User, onEvent func(assistantStreamEvent)) (raw, nativeID string, err error) {
	if !e.runMu.TryLock() {
		return "", "", fmt.Errorf("Bot 会话正在执行")
	}
	defer e.runMu.Unlock()
	if user.ID != e.plan.UserID {
		return "", "", fmt.Errorf("Bot 执行账号已变化，本轮未启动")
	}
	if err := e.session.authorizeCurrentOperation(ctx); err != nil {
		return "", "", err
	}
	if err := e.tracker.start(); err != nil {
		return "", "", err
	}
	finishCtx := ctx
	stopLease := func() {}
	if e.plan.RunnerLogin {
		if err := e.h.repo.BeginBotNativeLease(e.tracker.id); err != nil {
			return "", "", err
		}
		leaseCtx, cancel := context.WithCancelCause(ctx)
		ctx = leaseCtx
		done, stopped := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(stopped)
			ticker := time.NewTicker(30 * time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-done:
					return
				case <-ctx.Done():
					return
				case <-ticker.C:
					if err := e.session.authorizeCurrentOperation(ctx); err != nil {
						cancel(err)
						return
					}
					if err := e.h.repo.RenewBotNativeLease(e.tracker.id); err != nil {
						cancel(err)
						return
					}
				}
			}
		}()
		stopLease = func() { close(done); <-stopped; cancel(nil) }
	}
	defer func() {
		// Stop heartbeat before marking terminal; it must not renew a finished row.
		cause := context.Cause(ctx)
		stopLease()
		if cause != nil && err == nil {
			err = cause
		}
		if e.session.finished() && finishCtx.Err() != context.DeadlineExceeded && (err == nil || errors.Is(err, context.Canceled)) {
			e.tracker.finish(context.WithoutCancel(finishCtx), nativeID, nil)
		} else {
			e.tracker.finish(finishCtx, nativeID, err)
		}
	}()
	req.Model, req.SessionID, req.UserID = e.plan.Model, e.sessionID, user.ID
	req.Executor, _ = assistantModelEngine(e.plan.Model)
	req.SessionRoot = e.root
	if e.plan.RunnerLogin {
		machine, ok := e.h.repo.Runner(e.plan.RunnerID)
		if !ok || machine.OwnerUserID != user.ID || !runnerUsesLocalLogin(machine, assistantEngineCodex) || !e.h.repo.CanUseConversationRunner(machine, e.plan.ProjectID, user.ID) {
			err := fmt.Errorf("Codex 执行机器登录或项目授权已失效，本轮未启动")
			return "", "", err
		}
		if req.MCPConfig != "" && req.Settings != "" {
			mcp, settings, err := stageConversationToolFiles(e.root, agentToolFiles{MCPConfig: req.MCPConfig, Settings: req.Settings})
			if err != nil {
				return "", "", err
			}
			req.MCPConfig, req.Settings = mcp, settings
		}
		req.RemoteBinary, req.RunnerLogin = true, true
		req.Execute = e.h.conversationExecutor(e.session, e.root)
	}
	raw, nativeID, err = runAssistantCLI(ctx, req, user, onEvent)
	if engine, _ := assistantModelEngine(e.plan.Model); engine == assistantEngineCodex {
		if thread := readCodexThread(e.root, e.sessionID); thread != "" {
			nativeID = thread
		}
	}
	return raw, nativeID, err
}
