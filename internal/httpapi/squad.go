package httpapi

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"agentflow/internal/application/squad"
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
	Handoffs    map[string]squad.Preview `json:"handoffs,omitempty"`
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
		state, err := h.repo.IssueSquadPoll(ctx, c.Param("id"), actorID, time.Now().UTC().Add(-squad.QuestionExpiry))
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
	service := h.teamService()
	s, err := service.Store.Load(ctx, project.ID, issue.ID)
	if err != nil {
		squadStorageError(c, err)
		return
	}
	view, members, err := h.directory(c, project, s.Squad)
	if err != nil {
		squadStorageError(c, err)
		return
	}
	access := squad.Access{Issue: issue, Project: project, Members: members, CanWrite: view.CanWrite, RoleUpdates: view.roleUpdates}
	if c.Request.Method == http.MethodPost {
		if !view.CanWrite {
			respond(c, HTTPError{403, "请使用有项目编辑权限的个人账号参与小队"})
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var body squad.Command
		if err := c.ShouldBindJSON(&body); err != nil || body.Revision == nil {
			respond(c, HTTPError{400, "请提交完整操作及小队版本"})
			return
		}
		s, err = service.Submit(ctx, s, access, body, locale.Request(c.Request))
		var rejection *squad.Rejection
		if errors.As(err, &rejection) {
			code := http.StatusBadRequest
			if errors.Is(err, domain.ErrSquadMember) {
				code = http.StatusForbidden
			}
			if errors.Is(err, domain.ErrSquadConflict) {
				code = http.StatusConflict
			}
			respond(c, HTTPError{code, err.Error()})
			return
		}
	} else {
		s, err = service.Refresh(ctx, s, members)
	}
	if err != nil {
		squadStorageError(c, err)
		return
	}
	if incremental && s.Revision == since {
		unchanged(project.ID, issue.ID, view.ActorID, view.CanWrite)
		return
	}
	view.Squad, view.HasMore = s.Squad, s.HasMore
	view.Handoffs = access.Previews(s.Squad)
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
