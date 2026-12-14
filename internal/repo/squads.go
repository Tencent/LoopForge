package repo

import (
	"context"
	"errors"
	"slices"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SquadsRepo struct{ *deps }

type squadRow struct {
	AutoHandoff bool   `gorm:"not null;default:false"`
	ProjectID   string `gorm:"primaryKey;size:64"`
	IssueID     string `gorm:"primaryKey;size:64;index:idx_squad_issue"`
	Revision    int64
	AgentIDs    []string `gorm:"column:agent_ids;serializer:json;type:json"`
	UserIDs     []int64  `gorm:"column:user_ids;serializer:json;type:json"`
}

func (squadRow) TableName() string { return "issue_squads" }

// Keep assignment, state and run linkage queryable. Only the two variable
// lists use JSON. Task fields mirror domain.SquadTask (compile-time checked).
type squadTaskFields struct {
	ID            string `gorm:"primaryKey;size:64"`
	Title         string `gorm:"size:256"`
	Description   string `gorm:"type:text"`
	AgentID       string `gorm:"size:128"`
	UserID        int64
	DependsOn     []string `gorm:"serializer:json;type:json"`
	Question      bool
	ContextTaskID string                 `gorm:"size:64"`
	Status        string                 `gorm:"size:24"`
	AttemptID     string                 `gorm:"size:64"`
	RunID         string                 `gorm:"size:64;index:idx_squad_task_run"`
	RunStatus     string                 `gorm:"size:32"`
	Output        string                 `gorm:"type:text"`
	Error         string                 `gorm:"type:text"`
	Artifacts     []domain.SquadArtifact `gorm:"serializer:json;type:json"`
	CreatedAt     time.Time
	UpdatedAt     time.Time `gorm:"autoUpdateTime:false"`
}
type squadTaskRow struct {
	ProjectID string          `gorm:"size:64;uniqueIndex:idx_squad_task_order,priority:1"`
	IssueID   string          `gorm:"size:64;index:idx_squad_task_issue;uniqueIndex:idx_squad_task_order,priority:2"`
	Position  int             `gorm:"uniqueIndex:idx_squad_task_order,priority:3"`
	Fields    squadTaskFields `gorm:"embedded"`
}

func (squadTaskRow) TableName() string { return "issue_squad_tasks" }

type squadMessageFields struct {
	ID        string `gorm:"primaryKey;size:64"`
	Kind      string `gorm:"size:24"`
	UserID    int64
	AgentID   string `gorm:"size:128"`
	Name      string `gorm:"type:text"`
	Text      string `gorm:"type:text"`
	TaskID    string `gorm:"size:64"`
	RunID     string `gorm:"size:64"`
	CreatedAt time.Time
}
type squadMessageRow struct {
	ProjectID string             `gorm:"size:64;uniqueIndex:idx_squad_message_order,priority:1"`
	IssueID   string             `gorm:"size:64;index:idx_squad_message_issue;uniqueIndex:idx_squad_message_order,priority:2"`
	Revision  int64              `gorm:"uniqueIndex:idx_squad_message_order,priority:3"`
	Position  int                `gorm:"uniqueIndex:idx_squad_message_order,priority:4"`
	Fields    squadMessageFields `gorm:"embedded"`
}

func (squadMessageRow) TableName() string { return "issue_squad_messages" }

// A request-local snapshot tracks changed tasks and newly appended messages.
// The full audit log stays in the database. Polls read only a bounded window.
type SquadSnapshot struct {
	domain.Squad
	HasMore  bool
	initial  []time.Time
	messages int
}

const squadLatest = 100

func (r *SquadsRepo) IssueSquad(ctx context.Context, projectID, issueID string) (*SquadSnapshot, error) {
	s := &SquadSnapshot{Squad: domain.Squad{ProjectID: projectID, IssueID: issueID, UserIDs: []int64{}, AgentIDs: []string{}, Tasks: []domain.SquadTask{}, Messages: []domain.SquadMessage{}}}
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		scope := func() *gorm.DB { return tx.Where("project_id = ? AND issue_id = ?", projectID, issueID) }
		var row squadRow
		if err := scope().Take(&row).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil
			}
			return err
		}
		s.Revision, s.UserIDs, s.AgentIDs = row.Revision, row.UserIDs, row.AgentIDs
		s.AutoHandoff = row.AutoHandoff
		var tasks []squadTaskRow
		if err := scope().Order("position ASC").Find(&tasks).Error; err != nil {
			return err
		}
		for _, t := range tasks {
			s.Tasks = append(s.Tasks, domain.SquadTask(t.Fields))
			s.initial = append(s.initial, t.Fields.UpdatedAt)
		}
		var err error
		s.Messages, s.HasMore, err = squadMessages(tx, projectID, issueID, "")
		if err != nil {
			return err
		}
		s.messages = len(s.Messages)
		return nil
	})
	return s, err
}

// Commit a command, the modified tasks and their timeline atomically. Reserve
// an attempt by revision before queueing it, including across API replicas.
func (r *SquadsRepo) SaveIssueSquad(ctx context.Context, s *SquadSnapshot) error {
	revision := s.Revision + 1
	write := func(tx *gorm.DB) error {
		var issue issueRow
		if err := r.locking(tx.Select("id").Where("id = ? AND project_id = ?", s.IssueID, s.ProjectID)).Take(&issue).Error; err != nil {
			return err
		}
		row := squadRow{AutoHandoff: s.AutoHandoff, ProjectID: s.ProjectID, IssueID: s.IssueID, AgentIDs: s.AgentIDs, UserIDs: s.UserIDs}
		if s.Revision == 0 {
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
				return err
			}
		}
		row.Revision = revision
		result := tx.Model(&row).Where("revision = ?", s.Revision).Select("revision", "user_ids", "agent_ids", "auto_handoff").Updates(&row)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return domain.ErrSquadConflict
		}
		for i, t := range s.Tasks {
			if i < len(s.initial) && t.UpdatedAt.Equal(s.initial[i]) {
				continue
			}
			task := squadTaskRow{ProjectID: s.ProjectID, IssueID: s.IssueID, Position: i, Fields: squadTaskFields(t)}
			if i >= len(s.initial) {
				if err := tx.Create(&task).Error; err != nil {
					return err
				}
			} else if err := tx.Where("project_id = ? AND issue_id = ? AND id = ?", s.ProjectID, s.IssueID, t.ID).Select("*").Updates(&task).Error; err != nil {
				return err
			}
		}
		for i, msg := range s.Messages[s.messages:] {
			row := squadMessageRow{ProjectID: s.ProjectID, IssueID: s.IssueID, Revision: revision, Position: i, Fields: squadMessageFields(msg)}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		}
		return nil
	}
	// Only retry a rolled-back database transaction, never an agent call.
	if err := RetryDeadlock(func() error { return r.DB.WithContext(ctx).Transaction(write) }); err != nil {
		return err
	}
	s.Revision = revision
	s.initial = s.initial[:0]
	for _, t := range s.Tasks {
		s.initial = append(s.initial, t.UpdatedAt)
	}
	if len(s.Messages) > squadLatest {
		s.Messages = s.Messages[len(s.Messages)-squadLatest:]
		s.HasMore = true
	}
	s.messages = len(s.Messages)
	return nil
}

// SquadRun uses the unique attempt as its lookup key, so a worker can finish
// even if the API crashes immediately after storing the run. Read terminal
// node output once, without deserializing logs, telemetry or artifact bodies.
func (r *RunsRepo) SquadRun(ctx context.Context, projectID, attemptID, runID string) (domain.Run, error) {
	var row runRow
	q := r.DB.WithContext(ctx).Select("id", "status", "workflow_id", "execution_context").Where("workflow_id = ?", attemptID)
	if runID != "" {
		q = q.Where("id = ?", runID)
	}
	err := q.Order("created_at ASC").Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Run{}, nil
	}
	if err != nil {
		return domain.Run{}, err
	}
	run := runFromRow(row)
	if run.ExecutionContext.ProjectID != projectID {
		return domain.Run{}, domain.ErrSquadConflict
	}
	if domain.TerminalRunStatus(run.Status) {
		if err := r.loadRunNodes(&run); err != nil {
			return domain.Run{}, err
		}
		if err := r.loadArtifactMeta(&run); err != nil {
			return domain.Run{}, err
		}
	}
	return run, nil
}

// SquadPeople deliberately excludes credential and account configuration.
func (r *UsersRepo) SquadPeople(ctx context.Context, ids []int64) ([]domain.User, error) {
	var rows []userRow
	err := r.DB.WithContext(ctx).Select("id", "login_name", "chinese_name").Where("disabled_at IS NULL AND id IN ?", ids).Order("login_name").Find(&rows).Error
	users := make([]domain.User, 0, len(rows))
	for _, row := range rows {
		users = append(users, domain.User{ID: row.ID, LoginName: row.LoginName, ChineseName: row.ChineseName})
	}
	return users, err
}

// Show labels rather than hydrating private role prompts, skills and hooks
// on every group refresh. Match ValidateWorkflowAgentScopes ownership.
func (r *CatalogRepo) SquadAgents(ctx context.Context, projectID string) ([]domain.AgentDefinition, error) {
	owner, shared, description := r.sqlPayloadJSONText("projectId"), r.sqlPayloadJSONText("shared"), r.sqlPayloadJSONText("description")
	var rows []struct {
		ID, Name, Description, VersionTime string
	}
	err := r.DB.WithContext(ctx).Table("agents").Select("id, name, "+r.sqlPayloadJSONText("updatedAt")+" AS version_time, SUBSTR("+description+", 1, 400) AS description").
		Where(owner+" = ? OR ("+owner+" <> '' AND "+shared+" IN ('true', 1))", projectID).
		Order("name, id").Scan(&rows).Error
	result := make([]domain.AgentDefinition, 0, len(rows))
	for _, row := range rows {
		updated, _ := time.Parse(time.RFC3339Nano, row.VersionTime)
		result = append(result, domain.AgentDefinition{ID: row.ID, Name: row.Name, Description: row.Description, UpdatedAt: updated})
	}
	return result, err
}

// SquadPoll contains no chat text. Membership, project ownership and run
// state are checked in the same statement on every poll. A membership change
// does not increment a squad revision, so a revision alone cannot grant access.
type SquadPoll struct {
	IssueID, ProjectID               string
	Revision                         int64
	Refresh, MemberRead, MemberWrite bool
}

func (r *SquadsRepo) IssueSquadPoll(ctx context.Context, issueID string, actorID int64, questionExpiry time.Time) (SquadPoll, error) {
	var row struct {
		IssueID, ProjectID          string
		OwnerID, MemberID, Revision int64
		Role                        string
		HasMembers, Refresh         bool
	}
	// When a linked run is still in the recorded state, skip hydration even
	// for active groups. Missing runs, launch reservations, expired questions
	// and state transitions all require normal refresh and conflict handling.
	err := r.DB.WithContext(ctx).Raw(`SELECT i.id AS issue_id, p.id AS project_id,
 p.owner_user_id AS owner_id, m.user_id AS member_id, m.role, COALESCE(s.revision, 0) AS revision,
 EXISTS(SELECT 1 FROM project_members pm WHERE pm.project_id=p.id) AS has_members,
 EXISTS(SELECT 1 FROM issue_squad_tasks t LEFT JOIN runs run
       ON run.id=t.run_id AND run.workflow_id=t.attempt_id
       WHERE t.project_id=p.id AND t.issue_id=i.id AND t.status='running'
         AND ((t.question=1 AND (t.updated_at IS NULL OR t.updated_at <= ?))
           OR (COALESCE(t.question,0)=0 AND (run.id IS NULL OR run.status IS NULL OR t.run_status IS NULL OR run.status<>t.run_status)))) AS refresh
 FROM issues i JOIN projects p ON p.id=i.project_id
 LEFT JOIN project_members m ON m.project_id=p.id AND m.user_id=?
 LEFT JOIN issue_squads s ON s.project_id=p.id AND s.issue_id=i.id
 WHERE i.id=?`, questionExpiry, actorID, issueID).Scan(&row).Error
	if err != nil {
		return SquadPoll{}, err
	}
	p := domain.Project{OwnerID: row.OwnerID}
	if row.MemberID != 0 {
		p.Members = []domain.ProjectMember{{UserID: row.MemberID, Role: row.Role}}
	}
	open := p.OwnerID == 0 && !row.HasMembers
	return SquadPoll{IssueID: row.IssueID, ProjectID: row.ProjectID, Revision: row.Revision, Refresh: row.Refresh,
		MemberRead: open || p.HasMember(actorID), MemberWrite: open || p.HasWritableMember(actorID)}, nil
}

var ErrSquadCursor = errors.New("invalid squad message cursor")

func (r *SquadsRepo) IssueSquadBefore(ctx context.Context, projectID, issueID, before string) ([]domain.SquadMessage, bool, error) {
	return squadMessages(r.DB.WithContext(ctx), projectID, issueID, before)
}

// Keyset pagination is stable when other participants post concurrently.
func squadMessages(db *gorm.DB, projectID, issueID, before string) ([]domain.SquadMessage, bool, error) {
	scope := func() *gorm.DB { return db.Where("project_id = ? AND issue_id = ?", projectID, issueID) }
	q := scope()
	if before != "" {
		var at squadMessageRow
		if err := scope().Select("revision", "position").Where("id = ?", before).Take(&at).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				err = ErrSquadCursor
			}
			return nil, false, err
		}
		q = q.Where("(revision < ? OR (revision = ? AND position < ?))", at.Revision, at.Revision, at.Position)
	}
	var rows []squadMessageRow
	if err := q.Order("revision DESC, position DESC").Limit(squadLatest + 1).Find(&rows).Error; err != nil {
		return nil, false, err
	}
	more := len(rows) > squadLatest
	rows = rows[:min(len(rows), squadLatest)]
	slices.Reverse(rows)
	messages := make([]domain.SquadMessage, 0, len(rows))
	for _, m := range rows {
		messages = append(messages, domain.SquadMessage(m.Fields))
	}
	return messages, more, nil
}

func deleteIssueSquad(tx *gorm.DB, id string) error {
	// The caller holds the issue row lock, as does SaveIssueSquad. Delete
	// in that same lock order (squad, tasks, messages). Resolve primary
	// keys first: an issue-only DELETE used to lock unrelated squad rows
	// while holding locks on the message index in InnoDB.
	var projects []string
	if err := tx.Model(&squadRow{}).Where("issue_id = ?", id).Pluck("project_id", &projects).Error; err != nil {
		return err
	}
	for _, project := range projects {
		if err := tx.Where("project_id = ? AND issue_id = ?", project, id).Delete(&squadRow{}).Error; err != nil {
			return err
		}
	}
	for _, model := range []any{&squadTaskRow{}, &squadMessageRow{}} {
		if err := tx.Where("issue_id = ?", id).Delete(model).Error; err != nil {
			return err
		}
	}
	return nil
}

// A reassigned task no longer points at its prior run. Include historical
// timeline references when checking and cleaning up ALL workspaces. Never
// start deleting while a run is reserved but not yet bound to a run ID.
func linkSquadRuns(db *gorm.DB, ids []string, states map[string]*IssueDeletionState, runIssues map[string]map[string]bool, runIDs *[]string) error {
	var rows []struct{ IssueID, ID, RunID string }
	err := db.Raw(`SELECT issue_id, id, run_id FROM issue_squad_tasks
 WHERE issue_id IN ? AND (run_id <> '' OR (status='running' AND question=0))
 UNION SELECT issue_id, '', run_id FROM issue_squad_messages WHERE issue_id IN ? AND run_id <> ''`, ids, ids).Scan(&rows).Error
	if err != nil {
		return err
	}
	for _, row := range rows {
		state := states[row.IssueID]
		if state == nil {
			continue
		}
		if row.RunID == "" {
			if state.Block == nil {
				state.Block = &IssueDeletionBlock{Code: "active", TaskID: row.ID, Reason: "小队任务正在启动，请刷新小队进展后再删除"}
			}
			continue
		}
		if runIssues[row.RunID] == nil {
			runIssues[row.RunID] = map[string]bool{}
			*runIDs = append(*runIDs, row.RunID)
		}
		runIssues[row.RunID][row.IssueID] = true
	}
	return nil
}
