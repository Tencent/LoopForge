package repo

import "time"

type runnerRow struct {
	ID                     string     `gorm:"column:id;primaryKey;size:64"`
	Name                   string     `gorm:"column:name;size:255"`
	DisplayName            string     `gorm:"column:display_name;size:120"`
	Status                 string     `gorm:"column:status;index:idx_runners_status;size:32"`
	OS                     string     `gorm:"column:os;size:32"`
	Arch                   string     `gorm:"column:arch;size:32"`
	RunnerVersion          string     `gorm:"column:runner_version;size:64"`
	NativeSandboxAvailable bool       `gorm:"column:native_sandbox_available"`
	Labels                 []byte     `gorm:"column:labels;type:json"`
	MaxConcurrency         int        `gorm:"column:max_concurrency"`
	RunLimit               *int       `gorm:"column:run_limit"`
	OwnerUserID            *int64     `gorm:"column:owner_user_id;index:idx_runners_owner"`
	SharedProjectIDs       []byte     `gorm:"column:shared_project_ids;type:json"`
	LoginModels            []byte     `gorm:"column:login_model_catalogs;type:json"`
	SessionTokenHash       string     `gorm:"column:session_token_hash;index:idx_runners_session;size:64"`
	SessionExpiresAt       *time.Time `gorm:"column:session_expires_at"`
	Runtimes               []byte     `gorm:"column:runtimes;type:json"`
	LastSeenAt             *time.Time `gorm:"column:last_seen_at"`
	Created                *time.Time `gorm:"column:created_at"`
	Updated                *time.Time `gorm:"column:updated_at"`

	AllowPrivilegedSandbox bool `gorm:"column:allow_privileged_sandbox;default:false"`
}

func (runnerRow) TableName() string { return "runners" }

type runnerTaskRow struct {
	RunID        *string    `gorm:"column:run_id;size:64;index:idx_runner_tasks_run_state,priority:1"`
	Action       *string    `gorm:"column:action;size:64"`
	ID           string     `gorm:"column:id;primaryKey;size:64"`
	RunnerID     string     `gorm:"column:runner_id;index:idx_runner_tasks_runner;size:64"`
	Provider     string     `gorm:"column:provider;index:idx_runner_tasks_dispatch,priority:2;size:64"`
	Status       string     `gorm:"column:status;index:idx_runner_tasks_run_state,priority:2;index:idx_runner_tasks_dispatch;index:idx_runner_tasks_lease;index:idx_runner_tasks_owner_status,priority:2;size:32"`
	LeaseOwner   string     `gorm:"column:lease_owner;index:idx_runner_tasks_owner_status,priority:1;size:64"`
	LeaseUntil   *time.Time `gorm:"column:lease_until;index:idx_runner_tasks_lease,priority:2"`
	DesiredState string     `gorm:"column:desired_state;size:32"`
	Attempt      int        `gorm:"column:attempt"`
	MaxAttempts  int        `gorm:"column:max_attempts"`
	Payload      []byte     `gorm:"column:payload;type:json"`
	Created      *time.Time `gorm:"column:created_at"`
	Updated      *time.Time `gorm:"column:updated_at"`
}

func (runnerTaskRow) TableName() string { return "runner_tasks" }

type runnerTaskEventRow struct {
	TaskID string     `gorm:"column:task_id;primaryKey;size:64"`
	Seq    int64      `gorm:"column:seq;primaryKey"`
	Type   string     `gorm:"column:type;size:32"`
	Data   string     `gorm:"column:data;type:text"`
	Ts     *time.Time `gorm:"column:ts"`
}

func (runnerTaskEventRow) TableName() string { return "runner_task_events" }

type userRunnerPrefRow struct {
	UserID          int64      `gorm:"column:user_id;primaryKey"`
	DefaultRunnerID string     `gorm:"column:default_runner_id;size:64"`
	Updated         *time.Time `gorm:"column:updated_at"`
}

func (userRunnerPrefRow) TableName() string { return "user_runner_prefs" }

type userProjectRunnerPrefRow struct {
	UserID          int64  `gorm:"column:user_id;primaryKey;autoIncrement:false"`
	ProjectID       string `gorm:"column:project_id;primaryKey;size:64"`
	DefaultRunnerID string `gorm:"column:default_runner_id;not null;size:64;index:idx_user_project_runner_prefs_runner"`
	SelectionMode   string `gorm:"column:selection_mode;not null;default:'';size:32"`
}

func (userProjectRunnerPrefRow) TableName() string { return "user_project_runner_prefs" }

type platformRunnerSettingsRow struct {
	ID        int64      `gorm:"column:id;primaryKey;autoIncrement:false"`
	RunLimit  int        `gorm:"column:run_limit;not null"`
	UpdatedBy int64      `gorm:"column:updated_by;not null;default:0"`
	Updated   *time.Time `gorm:"column:updated_at"`

	AllowPrivilegedSandbox bool `gorm:"column:allow_privileged_sandbox;default:false"`
}

func (platformRunnerSettingsRow) TableName() string { return "platform_runner_settings" }
