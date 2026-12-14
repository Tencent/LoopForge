package repo

import "time"

// assistantPreferenceRow: a missing row means switches are off, messages queue
// and the agent picks conversation workspace sandboxes itself.
type assistantPreferenceRow struct {
	UserID              int64      `gorm:"column:user_id;primaryKey;autoIncrement:false"`
	ProactiveRoles      bool       `gorm:"column:proactive_roles;not null;default:false"`
	ProactiveSOPs       bool       `gorm:"column:proactive_sops;not null;default:false"`
	SteerOnSend         bool       `gorm:"column:steer_on_send;not null;default:false"`
	WorkspaceDriver     string     `gorm:"column:workspace_driver;type:varchar(16);not null;default:''"`
	Instructions        string     `gorm:"column:instructions;type:text"`
	Skills              *string    `gorm:"column:skills_json;type:text"`
	MemoryEnabled       bool       `gorm:"column:memory_enabled;not null;default:false"`
	Memory              string     `gorm:"column:memory;type:text"`
	ApprovalReviewMode  string     `gorm:"column:approval_review_mode;size:32;not null;default:''"`
	ApprovalReviewModel string     `gorm:"column:approval_review_model;size:160;not null;default:''"`
	ApprovalReviewAPI   *string    `gorm:"column:approval_review_api_json;type:text"`
	UpdatedAt           *time.Time `gorm:"column:updated_at"`
}

func (assistantPreferenceRow) TableName() string { return "assistant_preferences" }

type assistantSessionRow struct {
	ID        string     `gorm:"column:id;primaryKey;size:64"`
	UserID    int64      `gorm:"column:user_id;index:idx_assistant_sessions_user_updated"`
	ProjectID string     `gorm:"column:project_id;size:64"`
	Title     string     `gorm:"column:title;size:128"`
	Model     string     `gorm:"column:model;size:128"`
	Source    string     `gorm:"column:source;size:32;index:idx_assistant_sessions_source"`
	TaskID    string     `gorm:"column:task_id;size:64"`
	Payload   []byte     `gorm:"column:payload;type:json"`
	Created   *time.Time `gorm:"column:created_at"`
	Updated   *time.Time `gorm:"column:updated_at;index:idx_assistant_sessions_user_updated,priority:2"`
}

func (assistantSessionRow) TableName() string { return "assistant_sessions" }

type assistantTaskRow struct {
	ID          string     `gorm:"column:id;primaryKey;size:64"`
	UserID      int64      `gorm:"column:user_id;index:idx_assistant_tasks_user"`
	ProjectID   string     `gorm:"column:project_id;size:64"`
	Name        string     `gorm:"column:name;size:255"`
	Enabled     int        `gorm:"column:enabled;index:idx_assistant_tasks_due"`
	IntervalSec int        `gorm:"column:interval_sec"`
	LastRunAt   *time.Time `gorm:"column:last_run_at;index:idx_assistant_tasks_due,priority:2"`
	Payload     []byte     `gorm:"column:payload;type:json"`
	Created     *time.Time `gorm:"column:created_at"`
	Updated     *time.Time `gorm:"column:updated_at"`
}

func (assistantTaskRow) TableName() string { return "assistant_tasks" }
