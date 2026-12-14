package domain

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// The squad and the run have different lifecycles. A successful single-role
// run is a proposal for the group to review. It never delivers the issue.
type Squad struct {
	AutoHandoff bool           `json:"autoHandoff"`
	ProjectID   string         `json:"projectId"`
	IssueID     string         `json:"issueId"`
	Revision    int64          `json:"revision"`
	AgentIDs    []string       `json:"agentIds"`
	UserIDs     []int64        `json:"userIds"`
	Tasks       []SquadTask    `json:"tasks"`
	Messages    []SquadMessage `json:"messages"`
}

type SquadArtifact struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size"`
}

type SquadTask struct {
	ID            string          `json:"id"`
	Title         string          `json:"title"`
	Description   string          `json:"description"`
	AgentID       string          `json:"agentId"`
	UserID        int64           `json:"userId"`
	DependsOn     []string        `json:"dependsOn"`
	Question      bool            `json:"question"`
	ContextTaskID string          `json:"contextTaskId,omitempty"`
	Status        string          `json:"status"`
	AttemptID     string          `json:"-"`
	RunID         string          `json:"runId"`
	RunStatus     string          `json:"runStatus"`
	Output        string          `json:"output"`
	Error         string          `json:"error"`
	Artifacts     []SquadArtifact `json:"artifacts"`
	CreatedAt     time.Time       `json:"createdAt"`
	UpdatedAt     time.Time       `json:"updatedAt"`
}

type SquadMessage struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	UserID    int64     `json:"userId"`
	AgentID   string    `json:"agentId"`
	Name      string    `json:"name"`
	Text      string    `json:"text"`
	TaskID    string    `json:"taskId"`
	RunID     string    `json:"runId"`
	CreatedAt time.Time `json:"createdAt"`
}

// All names and permissions come from the current project, never the request.
type SquadMembers struct {
	ActorID int64
	Users   map[int64]string
	Agents  map[string]string
}

type SquadAction struct {
	Enabled     *bool    `json:"enabled,omitempty"`
	NextTaskID  string   `json:"nextTaskId,omitempty"`
	Revision    *int64   `json:"revision"`
	Action      string   `json:"action"`
	AgentIDs    []string `json:"agentIds"`
	UserIDs     []int64  `json:"userIds"`
	TaskID      string   `json:"taskId"`
	AgentID     string   `json:"agentId"`
	UserID      int64    `json:"userId"`
	DependsOn   []string `json:"dependsOn"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Text        string   `json:"text"`
}

var ErrSquadMember = errors.New("请先加入该需求的小队")
var ErrSquadConflict = errors.New("小队有新进展，请刷新后重试")

func (s *Squad) Task(id string) *SquadTask {
	for i := range s.Tasks {
		if s.Tasks[i].ID == id {
			return &s.Tasks[i]
		}
	}
	return nil
}

func (s *Squad) note(kind string, userID int64, agentID, name, text string, t *SquadTask, now time.Time) {
	m := SquadMessage{ID: NewTraceID(), Kind: kind, UserID: userID, AgentID: agentID, Name: name, Text: text, CreatedAt: now}
	if t != nil {
		m.TaskID, m.RunID = t.ID, t.RunID
	}
	s.Messages = append(s.Messages, m)
}

func (s *Squad) setTeam(a SquadAction, m SquadMembers, now time.Time) error {
	if !slices.Contains(a.UserIDs, m.ActorID) {
		a.UserIDs = append(a.UserIDs, m.ActorID)
	}
	if len(a.UserIDs) > 100 || len(a.AgentIDs) > 40 {
		return errors.New("小队最多支持 100 位成员和 40 个 Agent")
	}
	users, agents := []int64{}, []string{}
	names := []string{}
	for _, id := range a.UserIDs {
		if m.Users[id] == "" {
			return errors.New("只能邀请可编辑本项目的成员")
		}
		if !slices.Contains(users, id) {
			users = append(users, id)
			names = append(names, m.Users[id])
		}
	}
	for _, id := range a.AgentIDs {
		if m.Agents[id] == "" {
			return errors.New("请选择本项目可用的 Agent")
		}
		if !slices.Contains(agents, id) {
			agents = append(agents, id)
			names = append(names, m.Agents[id])
		}
	}
	// A writer outside the group can join, but cannot evict another member.
	joining := len(s.UserIDs) > 0 && !slices.Contains(s.UserIDs, m.ActorID)
	if joining {
		for _, id := range s.UserIDs {
			if m.Users[id] != "" && !slices.Contains(users, id) {
				return ErrSquadMember
			}
		}
		for _, id := range s.AgentIDs {
			if m.Agents[id] != "" && !slices.Contains(agents, id) {
				return ErrSquadMember
			}
		}
	}
	for _, t := range s.Tasks {
		if t.Status == "done" {
			continue
		}
		if (m.Users[t.UserID] != "" && !slices.Contains(users, t.UserID)) || (m.Agents[t.AgentID] != "" && !slices.Contains(agents, t.AgentID)) {
			return fmt.Errorf("请先移交任务「%s」", t.Title)
		}
	}
	s.UserIDs, s.AgentIDs = users, agents
	s.note("system", m.ActorID, "", m.Users[m.ActorID], "更新了小队成员 · "+strings.Join(names, "、"), nil, now)
	return nil
}

func (s *Squad) assign(t *SquadTask, a SquadAction, m SquadMembers, now time.Time) error {
	if (a.UserID == 0) == (a.AgentID == "") {
		return errors.New("请指定一位成员或一个 Agent")
	}
	label := m.Agents[a.AgentID]
	if a.AgentID != "" && (label == "" || !slices.Contains(s.AgentIDs, a.AgentID)) {
		return errors.New("请先把该 Agent 加入小队")
	}
	if a.UserID != 0 {
		label = m.Users[a.UserID]
		if label == "" || !slices.Contains(s.UserIDs, a.UserID) {
			return errors.New("请指定小队中的项目成员")
		}
	}
	t.AgentID, t.UserID, t.UpdatedAt = a.AgentID, a.UserID, now
	t.resetRun()
	t.Status = "blocked"
	s.unblock(now)
	if !t.Question || a.Action != "ask" {
		s.note("system", m.ActorID, "", m.Users[m.ActorID], fmt.Sprintf("将「%s」交给 %s", t.Title, label), t, now)
	}
	return nil
}

func (t *SquadTask) resetRun() {
	t.RunID, t.RunStatus, t.AttemptID, t.Output, t.Error = "", "", "", "", ""
	t.Artifacts = []SquadArtifact{}
}

func (s *Squad) unblock(now time.Time) {
	for i := range s.Tasks {
		t := &s.Tasks[i]
		if t.Status != "blocked" {
			continue
		}
		if slices.ContainsFunc(t.DependsOn, func(id string) bool { dep := s.Task(id); return dep == nil || dep.Status != "done" }) {
			continue
		}
		t.Status, t.UpdatedAt = "ready", now
		if t.UserID > 0 {
			t.Status = "human"
		}
	}
}

// Apply validates one command on a request-local snapshot. A non-empty
// returned ID reserves the attempt. Commit it before starting an executor.
func (s *Squad) Apply(a SquadAction, m SquadMembers, now time.Time) (string, error) {
	if a.Revision == nil || *a.Revision != s.Revision {
		return "", ErrSquadConflict
	}
	name := m.Users[m.ActorID]
	if name == "" || m.ActorID <= 0 {
		return "", ErrSquadMember
	}
	if a.Action == "team" {
		return "", s.setTeam(a, m, now)
	}
	if !slices.Contains(s.UserIDs, m.ActorID) {
		return "", ErrSquadMember
	}
	switch a.Action {
	case "coordinate":
		return "", s.setCoordination(a.Enabled, m, now)
	case "approve_next":
		return s.approveAndDispatch(a, m, now)
	}
	a.Text, a.Description, a.Title = strings.TrimSpace(a.Text), strings.TrimSpace(a.Description), strings.TrimSpace(a.Title)
	if len(a.Text) > 12<<10 || len(a.Description) > 12<<10 || utf8.RuneCountInString(a.Title) > 160 {
		return "", errors.New("标题最多 160 字，正文最多 12 KB")
	}
	t := s.Task(a.TaskID)
	if a.TaskID != "" && t == nil {
		return "", errors.New("该任务不在本需求下")
	}
	if a.Action == "message" || a.Action == "ask" {
		if a.Text == "" {
			return "", errors.New("请输入消息")
		}
		if a.Action == "message" {
			s.note("human", m.ActorID, "", name, a.Text, t, now)
			return "", nil
		}
		if a.AgentID == "" || a.UserID != 0 || len(a.DependsOn) != 0 {
			return "", errors.New("请指定一位小队 Agent 提问")
		}
		a.Title = SquadExcerpt(a.Text, 40)
		a.Description = a.Text
	}
	if a.Action == "task" || a.Action == "ask" {
		if a.Title == "" {
			return "", errors.New("请填写任务名称")
		}
		if len(s.Tasks) >= 500 || len(a.DependsOn) > 32 {
			return "", errors.New("单条需求最多 500 个小队任务，单项最多 32 个依赖")
		}
		// Only existing tasks can be dependencies. Dependencies are immutable,
		// so a cycle or a cross-issue handoff cannot be introduced.
		deps := []string{}
		for _, id := range a.DependsOn {
			if s.Task(id) == nil {
				return "", errors.New("只能依赖本需求下已有的任务")
			}
			if !slices.Contains(deps, id) {
				deps = append(deps, id)
			}
		}
		s.Tasks = append(s.Tasks, SquadTask{ID: NewTraceID(), Title: a.Title, Description: a.Description, DependsOn: deps, Question: a.Action == "ask", CreatedAt: now})
		t = &s.Tasks[len(s.Tasks)-1]
		if t.Question {
			t.ContextTaskID = a.TaskID
			s.note("human", m.ActorID, "", name, "@"+m.Agents[a.AgentID]+" "+a.Text, t, now)
		}
		if err := s.assign(t, a, m, now); err != nil {
			return "", err
		}
		if !t.Question {
			return "", nil
		}
		a.Action = "start"
	}
	if t == nil {
		return "", errors.New("请选择任务")
	}
	if t.Status == "running" || t.Status == "done" {
		return "", errors.New("执行中或已通过的任务不能修改，请先在运行详情中停止执行")
	}
	if a.Action == "assign" {
		return "", s.assign(t, a, m, now)
	}
	if t.Status == "blocked" {
		return "", errors.New("请先完成并确认前置任务")
	}
	var action string
	switch a.Action {
	case "start":
		return s.reserve(t, m, now, false)
	case "takeover":
		action = "接手"
		t.AgentID, t.UserID, t.Status = "", m.ActorID, "human"
		t.Error = ""
	case "submit":
		if t.UserID != m.ActorID || t.Status != "human" {
			return "", errors.New("只能提交由自己接手的任务")
		}
		if a.Text == "" {
			return "", errors.New("请填写交付说明")
		}
		t.Status, t.Output = "review", a.Text
		s.note("human", m.ActorID, "", name, a.Text, t, now)
		a.Text = ""
		action = "提交了"
	case "approve", "reject":
		if t.Status != "review" {
			return "", errors.New("该任务尚未提交确认")
		}
		if a.Action == "reject" {
			if a.Text == "" {
				return "", errors.New("请说明需要修改的内容")
			}
			t.Status = "ready"
			if t.UserID > 0 {
				t.Status = "human"
			}
			action = "退回"
		} else {
			action = "通过了"
			t.Status = "done"
			s.unblock(now)
		}
	default:
		return "", errors.New("不支持该小队操作")
	}
	t.UpdatedAt = now
	if a.Text != "" {
		s.note("human", m.ActorID, "", name, a.Text, t, now)
	}
	s.note("system", m.ActorID, "", name, action+"「"+t.Title+"」", t, now)
	return "", nil
}

func SquadExcerpt(text string, max int) string {
	for i := range text {
		if max == 0 {
			return text[:i] + "…"
		}
		max--
	}
	return text
}

func (s *Squad) Fail(t *SquadTask, reason string, now time.Time) {
	t.Status, t.Error, t.UpdatedAt = "failed", reason, now
	s.note("system", 0, "", "LoopForge", "「"+t.Title+"」未完成 · "+reason, t, now)
}

func (s *Squad) Propose(t *SquadTask, name, output string, artifacts []SquadArtifact, now time.Time) {
	t.Status, t.Output, t.Artifacts, t.UpdatedAt = "review", output, artifacts, now
	s.note("agent", 0, t.AgentID, name, output, t, now)
}

// Only the reservation is created under the revision check. The handler
// launches a worker after the repository commits it and its audit entry.
func (s *Squad) reserve(t *SquadTask, m SquadMembers, now time.Time, coordinated bool) (string, error) {
	if (t.Status != "ready" && t.Status != "failed") || !slices.Contains(s.AgentIDs, t.AgentID) || m.Agents[t.AgentID] == "" {
		return "", errors.New("请先指定可执行的小队 Agent")
	}
	if t.Question {
		active := 0
		for _, other := range s.Tasks {
			if other.Question && other.Status == "running" {
				active++
			}
		}
		if active >= 4 {
			return "", errors.New("小队已有四条提问正在处理，请稍后再试")
		}
	}
	t.resetRun()
	t.AttemptID, t.Status, t.UpdatedAt = "squad-"+NewTraceID(), "running", now
	name := m.Users[m.ActorID]
	if coordinated {
		s.note("system", m.ActorID, "", "PM", fmt.Sprintf("收到 %s 的验收，交给 %s 继续「%s」", name, m.Agents[t.AgentID], t.Title), t, now)
	} else if !t.Question {
		s.note("system", m.ActorID, "", name, "请 "+m.Agents[t.AgentID]+" 执行「"+t.Title+"」", t, now)
	}
	return t.ID, nil
}
