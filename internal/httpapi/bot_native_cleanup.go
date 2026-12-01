package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/repo"
	"agentflow/internal/runtime"
	"encoding/hex"
	"fmt"
	"net/http"
	"time"
)

// Native CLI logs of Bot turns (stage H). Bot turns run in the user's shared
// CLI home (assistantCLIHome), next to logs of other sources, so the cleanup
// only removes files the mapping identifies: the requested or reported
// session ID as the file name. It never follows symbolic links, never leaves
// the home of the user the mapping belongs to, and records each removed
// path relative to that home.

// botNativeScopeHome identifies Bot logs in a platform-owned CLI home.
// Remote Runner logs use their separately recorded transient-home scope.
const botNativeScopeHome = "assistant-cli-home"

func botNativeSessionIDOK(id string) bool {
	id = strings.TrimSpace(id)
	return len(id) >= 8 && len(id) <= 191 && id != "." && id != ".." && !strings.ContainsAny(id, `/\*?[]`+"\x00")
}

// botNativeMatcher reports whether a file or directory name belongs to one of
// the session IDs of an engine, and which ID.
type botNativeMatcher func(name string, ids map[string]string) (string, bool)

func botNativeEngineRoots(engine, home string) ([]string, botNativeMatcher) {
	byName := func(name string, ids map[string]string) (string, bool) {
		for id, mapping := range ids {
			if assistantCLISessionName(name, id) {
				return mapping, true
			}
		}
		return "", false
	}
	switch engine {
	case "", assistantEngineCodeBuddy:
		return []string{filepath.Join(home, ".codebuddy", "projects"), filepath.Join(home, ".codebuddy", "sessions")}, byName
	case assistantEngineClaude:
		return []string{filepath.Join(home, ".claude", "projects")}, byName
	case assistantEngineCodex:
		// rollout-<timestamp>-<thread id>.jsonl under sessions/YYYY/MM/DD.
		return []string{filepath.Join(home, ".codex", "sessions")}, func(name string, ids map[string]string) (string, bool) {
			if !strings.HasPrefix(name, "rollout-") || !strings.HasSuffix(name, ".jsonl") {
				return "", false
			}
			for id, mapping := range ids {
				if strings.HasSuffix(name, "-"+id+".jsonl") {
					return mapping, true
				}
			}
			return "", false
		}
	}
	return nil, nil
}

// cleanBotNativeLogs is the botinteraction.NativeLogCleaner of the platform.
// Mappings are grouped by user and engine so each log tree is walked once.
func cleanBotNativeLogs(ctx context.Context, due []repo.BotNativeCleanup) []repo.BotNativeCleanupResult {
	results := make(map[string]*repo.BotNativeCleanupResult, len(due))
	type group struct {
		userID int64
		engine string
	}
	groups := map[group]map[string]string{}
	interrupted := map[group]bool{}
	codexKeys := map[int64][]string{}
	for _, item := range due {
		res := &repo.BotNativeCleanupResult{ID: item.ID, Status: repo.BotNativeCleanupMissing}
		results[item.ID] = res
		if item.StorageScope != botNativeScopeHome || item.UserID <= 0 {
			res.Status, res.Detail = repo.BotNativeCleanupUnsupported, "未知的存储范围："+item.StorageScope
			continue
		}
		if roots, _ := botNativeEngineRoots(item.Engine, ""); roots == nil {
			res.Status, res.Detail = repo.BotNativeCleanupUnsupported, "该 CLI 的原生日志位置未登记，需人工核查："+item.Engine
			continue
		}
		ids := []string{item.NativeID}
		if item.Engine != assistantEngineCodex {
			ids = append(ids, item.RequestedSessionID)
		} else if botNativeSessionIDOK(item.RequestedSessionID) {
			codexKeys[item.UserID] = append(codexKeys[item.UserID], item.RequestedSessionID)
		}
		key := group{item.UserID, item.Engine}
		if groups[key] == nil {
			groups[key] = map[string]string{}
		}
		for _, id := range ids {
			if !botNativeSessionIDOK(id) {
				continue
			}
			groups[key][id] = item.ID
		}
	}
	for key, ids := range groups {
		if ctx.Err() != nil {
			interrupted[key] = true
			continue
		}
		if len(ids) == 0 {
			continue
		}
		home := assistantCLIHome(key.userID)
		info, err := os.Lstat(home)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() {
			for _, mapping := range ids {
				results[mapping].Status, results[mapping].Detail = repo.BotNativeCleanupError, "CLI HOME 不可用或不是目录"
			}
			continue
		}
		realHome, err := filepath.EvalSymlinks(home)
		if err != nil {
			continue
		}
		roots, match := botNativeEngineRoots(key.engine, home)
		for _, root := range roots {
			// The log tree must really live inside this home: a symbolic
			// link on the way (for example ~/.codebuddy) is not followed.
			if real, err := filepath.EvalSymlinks(root); err != nil || real != filepath.Join(realHome, strings.TrimPrefix(root, home)) {
				continue
			}
			err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
				if err := ctx.Err(); err != nil {
					return err
				}
				if err != nil {
					if path == root {
						return fs.SkipDir
					}
					return nil
				}
				if path == root {
					return nil
				}
				if d.Type()&os.ModeSymlink != 0 {
					return nil
				}
				mapping, ok := match(d.Name(), ids)
				if !ok {
					return nil
				}
				res := results[mapping]
				rel, relErr := filepath.Rel(home, path)
				if relErr != nil || strings.HasPrefix(rel, "..") {
					res.Status, res.Detail = repo.BotNativeCleanupError, "日志路径不在该用户的 CLI HOME 内"
					return nil
				}
				if err := os.RemoveAll(path); err != nil {
					res.Status, res.Detail = repo.BotNativeCleanupError, "删除失败："+rel
				} else {
					res.Paths = append(res.Paths, filepath.ToSlash(rel))
					if res.Status != repo.BotNativeCleanupError {
						res.Status = repo.BotNativeCleanupRemoved
					}
				}
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			})
			if err != nil {
				interrupted[key] = true
				break
			}
		}
	}
	for userID, keys := range codexKeys {
		if !interrupted[group{userID, assistantEngineCodex}] {
			forgetCodexThreads(assistantSessionRoot(userID), keys)
		}
	}
	out := make([]repo.BotNativeCleanupResult, 0, len(due))
	for _, item := range due {
		res := results[item.ID]
		// Other files in an interrupted tree may still belong to any of its mappings.
		if res.Status != repo.BotNativeCleanupUnsupported && interrupted[group{item.UserID, item.Engine}] {
			continue
		}
		sort.Strings(res.Paths)
		if res.Status == repo.BotNativeCleanupMissing && res.Detail == "" {
			res.Detail = "未找到映射指向的日志文件（可能已被删除）"
		}
		out = append(out, *res)
	}
	return out
}

// forgetCodexThreads removes Bot session keys from the Codex thread index of
// a user's shared root.
func forgetCodexThreads(root string, keys []string) {
	codexThreadsMu.Lock()
	defer codexThreadsMu.Unlock()
	data, err := os.ReadFile(codexThreadsPath(root))
	if err != nil {
		return
	}
	threads := map[string]string{}
	if json.Unmarshal(data, &threads) != nil {
		return
	}
	changed := false
	for _, key := range keys {
		if _, ok := threads[key]; ok {
			delete(threads, key)
			changed = true
		}
	}
	if !changed {
		return
	}
	if data, err = json.Marshal(threads); err == nil {
		_ = os.WriteFile(codexThreadsPath(root), data, 0o600)
	}
}

// cleanBotNativeLogs dispatches only recorded Bot transient homes. Project
// access may have been revoked since the turn; ownership must still match.
func (h *assistantHandlers) cleanBotNativeLogs(ctx context.Context, due []repo.BotNativeCleanup) []repo.BotNativeCleanupResult {
	out := make(map[string]repo.BotNativeCleanupResult, len(due))
	local := []repo.BotNativeCleanup{}
	type target struct {
		runner, key string
		user        int64
	}
	groups := map[target][]repo.BotNativeCleanup{}
	for _, item := range due {
		if item.StorageScope != botNativeScopeRunner {
			local = append(local, item)
			continue
		}
		res := repo.BotNativeCleanupResult{ID: item.ID, Status: repo.BotNativeCleanupError, Detail: "远程会话位置无效，需人工核查"}
		key, err := hex.DecodeString(item.RunnerSessionKey)
		if item.UserID <= 0 || item.Engine != assistantEngineCodex || err != nil || len(key) != 32 || hex.EncodeToString(key) != item.RunnerSessionKey || item.RunnerID == "" {
			out[item.ID] = res
			continue
		}
		machine, ok := h.repo.Runner(item.RunnerID)
		if !ok || machine.OwnerUserID != item.UserID {
			out[item.ID] = res
			continue
		}
		k := target{item.RunnerID, item.RunnerSessionKey, item.UserID}
		groups[k] = append(groups[k], item)
	}
	for _, res := range cleanBotNativeLogs(ctx, local) {
		out[res.ID] = res
	}
	for target, items := range groups {
		if ctx.Err() != nil {
			break
		}
		err := h.discardBotRunnerHome(ctx, target.runner, target.key, target.user)
		if err == nil {
			err = removeBotCLIAssets(target.user, target.key)
		}
		for _, item := range items {
			res := repo.BotNativeCleanupResult{ID: item.ID, Status: repo.BotNativeCleanupRemoved, Paths: []string{"transient/" + target.key}}
			if err != nil {
				res.Status, res.Paths, res.Detail = repo.BotNativeCleanupError, nil, "远程 Bot 会话清理失败，可重试"
				if machine, ok := h.repo.Runner(target.runner); ok && !machine.SupportsSafeBotCleanup() {
					res.Detail = "需升级 Runner 至 " + domain.RunnerVersionSafeBotCleanup + " 后安全清理 Bot 会话"
				}
			}
			out[item.ID] = res
		}
	}
	results := make([]repo.BotNativeCleanupResult, 0, len(due))
	for _, item := range due {
		if res, ok := out[item.ID]; ok {
			results = append(results, res)
		}
	}
	return results
}

func (h *assistantHandlers) discardBotRunnerHome(ctx context.Context, runnerID, key string, userID int64) error {
	machine, ok := h.repo.Runner(runnerID)
	if !ok || machine.OwnerUserID != userID || machine.Status != domain.RunnerStatusOnline || !machine.SupportsSafeBotCleanup() || h.runnerControls == nil {
		return errAssistantExecutionUnavailable
	}
	raw, err := json.Marshal(runtime.ConversationProcessRequest{Operation: "discard", SessionKey: key, Transient: true})
	if err != nil {
		return err
	}
	callCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	response, err := h.runnerControls.requestWorkspace(callCtx, runnerID, domain.RunnerWorkspaceRequest{Operation: domain.RunnerWorkspaceOperationConversationCLI, Conversation: raw})
	if err != nil {
		return err
	}
	if response.Error != "" || response.Status != http.StatusOK {
		return fmt.Errorf("Runner 未确认会话清理")
	}
	return nil
}

// Only a validated hashed key below the actor's private API root may be
// removed. Refuse symlinked parents so this cannot traverse into another home.
func removeBotCLIAssets(userID int64, key string) error {
	return runtime.RemoveConversationRootAt(assistantSessionBase(), filepath.Join(fmt.Sprint(userID), "bot-cli", key))
}
