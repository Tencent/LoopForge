package httpapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/repo"

	"github.com/gin-gonic/gin"
)

type squadHandlers struct {
	*deps
	assistant *assistantHandlers
}

type squadPerson struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type squadAgent struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type squadView struct {
	*domain.Squad
	Handoffs    map[string]squadHandoffPreview `json:"handoffs,omitempty"`
	roleUpdates map[string]time.Time
	HasMore     bool          `json:"hasMore"`
	ActorID     int64         `json:"actorId"`
	CanWrite    bool          `json:"canWrite"`
	Agents      []squadAgent  `json:"agents"`
	People      []squadPerson `json:"people"`
}

func (h *squadHandlers) directory(c *gin.Context, project domain.Project, s *domain.Squad) (squadView, domain.SquadMembers, error) {
	v := squadView{Squad: s, Agents: []squadAgent{}, People: []squadPerson{}}
	if u, ok := h.requestUser(c.Request, true); ok && u.ID > 0 {
		v.ActorID = u.ID
		v.CanWrite = h.projectWriterAllowed(c, project.ID, u.ID)
	}
	m := domain.SquadMembers{ActorID: v.ActorID, Agents: map[string]string{}, Users: map[int64]string{}}
	ctx := c.Request.Context()
	ids := []int64{project.OwnerID}
	if v.CanWrite {
		ids = append(ids, v.ActorID)
	}
	// Open projects do not imply a public directory of all platform accounts.
	// A writer can join, then the rest of the group can assign work to them.
	if project.OwnerID == 0 && len(project.Members) == 0 {
		ids = append(ids, s.UserIDs...)
	}
	for _, p := range project.Members {
		if project.HasWritableMember(p.UserID) {
			ids = append(ids, p.UserID)
		}
	}
	people, err := h.repo.SquadPeople(ctx, ids)
	if err != nil {
		return v, m, err
	}
	for _, u := range people {
		name := strings.TrimSpace(u.ChineseName)
		if name == "" {
			name = u.LoginName
		}
		v.People = append(v.People, squadPerson{ID: u.ID, Name: name})
		m.Users[u.ID] = name
	}
	v.CanWrite = v.CanWrite && m.Users[v.ActorID] != ""
	agents, err := h.repo.SquadAgents(ctx, project.ID)
	if err != nil {
		return v, m, err
	}
	v.roleUpdates = make(map[string]time.Time, len(agents))
	for _, a := range agents {
		v.roleUpdates[a.ID] = a.UpdatedAt
		v.Agents = append(v.Agents, squadAgent{ID: a.ID, Name: a.Name, Description: a.Description})
		m.Agents[a.ID] = a.Name
	}
	return v, m, nil
}

func squadStorageError(c *gin.Context, err error) {
	if errors.Is(err, domain.ErrSquadConflict) {
		respond(c, HTTPError{http.StatusConflict, err.Error()})
		return
	}
	respond(c, HTTPError{http.StatusInternalServerError, "暂时无法同步小队进展，请稍后刷新"})
}

const squadQuestionExpiry = squadQuestionTimeout + 30*time.Second

func (h *squadHandlers) squad(c *gin.Context) {
	ctx := c.Request.Context()
	c.Header("Cache-Control", "private, no-store")
	since, parseErr := strconv.ParseInt(c.Query("since"), 10, 64)
	incremental := c.Request.Method == http.MethodGet && c.Query("before") == "" && parseErr == nil && since >= 0
	unchanged := func(projectID, issueID string, actorID int64, canWrite bool) {
		c.JSON(200, gin.H{"unchanged": true, "projectId": projectID, "issueId": issueID, "actorId": actorID, "canWrite": canWrite, "revision": since})
	}
	if incremental {
		var actorID int64
		user, authenticated := h.requestUser(c.Request, true)
		if authenticated {
			actorID = user.ID
		}
		state, err := h.repo.IssueSquadPoll(ctx, c.Param("id"), actorID, time.Now().UTC().Add(-squadQuestionExpiry))
		if err != nil {
			squadStorageError(c, err)
			return
		}
		// An absent project/issue falls through for the standard 403/404.
		if state.ProjectID != "" && state.Revision == since && !state.Refresh {
			unrestricted := !authRequired() || !authenticated || (!state.MemberWrite && h.isPlatformAdmin(c.Request))
			if !unrestricted && !state.MemberRead {
				respond(c, HTTPError{403, "无权访问项目小队"})
				return
			}
			unchanged(state.ProjectID, state.IssueID, actorID, actorID > 0 && (unrestricted || state.MemberWrite))
			return
		}
	}
	issue, found := h.repo.Issue(c.Param("id"))
	if !found || issue.ProjectID == "" {
		respond(c, HTTPError{404, "需求不存在"})
		return
	}
	project, found := h.repo.Project(issue.ProjectID)
	if !found || !h.projectReadAllowed(c.Request, project) {
		respond(c, HTTPError{403, "无权访问项目小队"})
		return
	}
	if before := c.Query("before"); before != "" && c.Request.Method == http.MethodGet {
		messages, more, err := h.repo.IssueSquadBefore(ctx, project.ID, issue.ID, before)
		if errors.Is(err, repo.ErrSquadCursor) {
			respond(c, HTTPError{404, "找不到更早的消息，请刷新后重试"})
			return
		}
		if err != nil {
			squadStorageError(c, err)
			return
		}
		c.JSON(200, gin.H{"messages": messages, "hasMore": more})
		return
	}
	s, err := h.repo.IssueSquad(ctx, project.ID, issue.ID)
	if err != nil {
		squadStorageError(c, err)
		return
	}
	view, members, err := h.directory(c, project, &s.Squad)
	if err != nil {
		squadStorageError(c, err)
		return
	}
	if c.Request.Method == http.MethodPost {
		if !view.CanWrite {
			respond(c, HTTPError{403, "请使用有项目编辑权限的个人账号参与小队"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var body struct {
			domain.SquadAction
			Plan          issueLoopRequest `json:"plan"`
			HandoffDigest string           `json:"handoffDigest"`
		}
		if err := c.ShouldBindJSON(&body); err != nil || body.Revision == nil {
			respond(c, HTTPError{400, "请提交完整操作及小队版本"})
			return
		}
		if body.Action == "approve_next" {
			if !slices.Contains(s.UserIDs, view.ActorID) {
				respond(c, HTTPError{403, domain.ErrSquadMember.Error()})
				return
			}
			preview, ok := view.previewHandoffs(issue, project, members)[body.TaskID]
			if !ok || preview.Digest != body.HandoffDigest || preview.TaskID != body.NextTaskID {
				respond(c, HTTPError{409, domain.ErrSquadConflict.Error()})
				return
			}
		}
		var taskID string
		if body.Action == "assemble" {
			taskID, err = h.assemble(c, issue, &s.Squad, members, body.SquadAction, body.Plan)
		} else {
			taskID, err = s.Apply(body.SquadAction, members, time.Now().UTC())
		}
		if err != nil {
			code := 400
			if errors.Is(err, domain.ErrSquadMember) {
				code = 403
			}
			if errors.Is(err, domain.ErrSquadConflict) {
				code = 409
			}
			respond(c, HTTPError{code, err.Error()})
			return
		}
		if err = h.repo.SaveIssueSquad(ctx, s); err != nil {
			squadStorageError(c, err)
			return
		}
		if taskID != "" {
			task := s.Task(taskID)
			launchErr := h.launch(ctx, issue, &s.Squad, *task, view.ActorID)
			// Save failure details or recover a persisted run even when the initiating
			// client disconnected. Do not retry the launch itself.
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
			defer cancel()
			if launchErr != nil {
				reason := h.safeResult(view.ActorID, launchErr.Error(), 500)
				s, err = h.failLaunch(ctx, s, taskID, task.AttemptID, reason)
				if err != nil {
					squadStorageError(c, err)
					return
				}
			}
		}
	}
	s, err = h.refresh(ctx, s, members)
	if err != nil {
		squadStorageError(c, err)
		return
	}
	if incremental && s.Revision == since {
		unchanged(project.ID, issue.ID, view.ActorID, view.CanWrite)
		return
	}
	view.Squad, view.HasMore = &s.Squad, s.HasMore
	view.Handoffs = view.previewHandoffs(issue, project, members)
	c.JSON(200, view)
}

func (h *squadHandlers) launch(ctx context.Context, issue domain.Issue, s *domain.Squad, t domain.SquadTask, actor int64) error {
	if h.engine == nil {
		return errors.New("当前服务未启用任务执行")
	}
	current, found := h.repo.Issue(issue.ID)
	if !found || current.ProjectID != s.ProjectID {
		return errors.New("需求已移出本项目")
	}
	lang := locale.FromContext(ctx)
	if reason := current.ExecutionBlockedReason(); reason != "" {
		return errors.New(reason)
	}
	if t.Question {
		return h.ask(ctx, current, s, t, actor)
	}
	if reason := domain.IssuePrerequisitesBlockedReason(h.repo.UnmetIssuePrerequisites(current), lang); reason != "" {
		return errors.New(reason)
	}
	repositories, err := issueRunRepositories(h.deps, current, false)
	if err != nil {
		return err
	}
	ec := domain.TelemetryContext{ProjectID: s.ProjectID, Language: string(lang), ResponsibleUserID: actor, IssueRunnerID: current.ExecutionRunnerID}
	input := h.squadInput(ctx, current, s, t, actor)
	_, err = h.engine.StartSquadAgent(ctx, t, input, repositories, ec)
	return err
}

func (h *squadHandlers) safeResult(actorID int64, text string, limit int) string {
	user, _ := h.repo.User(actorID)
	return domain.SquadExcerpt(redactSecretValues(redactAgentToolResult(text, user)), limit)
}

// Only the matching reservation can be failed. Concurrent group messages
// may move the revision during startup; merge them instead of dropping them.
func (h *squadHandlers) failLaunch(ctx context.Context, s *repo.SquadSnapshot, taskID, attempt, reason string) (*repo.SquadSnapshot, error) {
	for range 4 {
		t := s.Task(taskID)
		if t == nil || t.Status != "running" || t.AttemptID != attempt || t.RunID != "" {
			return s, nil
		}
		s.Fail(t, reason, time.Now().UTC())
		err := h.repo.SaveIssueSquad(ctx, s)
		if !errors.Is(err, domain.ErrSquadConflict) {
			return s, err
		}
		s, err = h.repo.IssueSquad(ctx, s.ProjectID, s.IssueID)
		if err != nil {
			return nil, err
		}
	}
	return nil, domain.ErrSquadConflict
}

// A worker may finish while nobody is viewing the group. Folding its durable
// result into the timeline on the next read also works after an API restart.
// Revision comparison prevents duplicate replies from simultaneous pollers.
func (h *squadHandlers) refresh(ctx context.Context, s *repo.SquadSnapshot, m domain.SquadMembers) (*repo.SquadSnapshot, error) {
	for range 4 {
		changed := false
		for i := range s.Tasks {
			t := &s.Tasks[i]
			if t.Status != "running" {
				continue
			}
			if t.Question {
				if time.Since(t.UpdatedAt) > squadQuestionExpiry {
					s.Fail(t, "本次提问已中断，请重试或接手", time.Now().UTC())
					changed = true
				}
				continue
			}
			run, err := h.repo.SquadRun(ctx, s.ProjectID, t.AttemptID, t.RunID)
			if err != nil {
				return nil, err
			}
			now := time.Now().UTC()
			if run.ID == "" {
				if now.Sub(t.UpdatedAt) > 10*time.Minute {
					s.Fail(t, "执行记录不存在，请重试或接手", now)
					changed = true
				}
				continue
			}
			if t.RunID == run.ID && t.RunStatus == run.Status {
				continue
			}
			t.RunID, t.RunStatus, t.UpdatedAt = run.ID, run.Status, now
			changed = true
			node := run.Nodes["agent"]
			switch run.Status {
			case "succeeded":
				output := ""
				if node != nil {
					output = h.safeResult(run.ExecutionContext.ResponsibleUserID, node.Output, 3600)
				}
				if output == "" {
					output = "执行已完成，详情见本次运行。"
				}
				artifacts := []domain.SquadArtifact{}
				for _, a := range run.Artifacts {
					if run.ArtifactIsStale(a) {
						continue
					}
					artifacts = append(artifacts, domain.SquadArtifact{ID: a.ID, Name: a.Name, Path: a.Path, Size: a.Size})
				}
				name := m.Agents[t.AgentID]
				if name == "" {
					name = t.AgentID
				}
				s.Propose(t, name, output, artifacts, now)
			case "failed", "cancelled":
				reason := "执行失败，请打开运行详情查看原因"
				if run.Status == "cancelled" {
					reason = "本次运行已取消"
				} else if node != nil && node.Error != "" {
					reason = h.safeResult(run.ExecutionContext.ResponsibleUserID, node.Error, 500)
				}
				s.Fail(t, reason, now)
			}
		}
		if !changed {
			return s, nil
		}
		err := h.repo.SaveIssueSquad(ctx, s)
		if !errors.Is(err, domain.ErrSquadConflict) {
			return s, err
		}
		s, err = h.repo.IssueSquad(ctx, s.ProjectID, s.IssueID)
		if err != nil {
			return nil, err
		}
	}
	return nil, domain.ErrSquadConflict
}
