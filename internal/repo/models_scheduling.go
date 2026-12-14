package repo

import "time"

type scheduleJobRow struct {
	ID      string     `gorm:"column:id;primaryKey;size:64"`
	Name    string     `gorm:"column:name;size:255"`
	Enabled int        `gorm:"column:enabled"`
	Payload []byte     `gorm:"column:payload;type:json"`
	Updated *time.Time `gorm:"column:updated_at"`
}

func (scheduleJobRow) TableName() string { return "schedule_jobs" }

// scheduleJobExecutionRow is one schedule job execution; the indexed columns
// mirror the payload for filtering.
type scheduleJobExecutionRow struct {
	ID        string     `gorm:"column:id;primaryKey;size:80"`
	JobID     string     `gorm:"column:job_id;size:64;index:idx_schedule_job_executions_job"`
	ProjectID string     `gorm:"column:project_id;size:64;index:idx_schedule_job_executions_project"`
	TraceID   string     `gorm:"column:trace_id;size:64;index:idx_schedule_job_executions_trace"`
	Status    string     `gorm:"column:status;size:32"`
	Payload   []byte     `gorm:"column:payload;type:json"`
	Started   *time.Time `gorm:"column:started_at;index:idx_schedule_job_executions_started"`
	Updated   *time.Time `gorm:"column:updated_at"`
}

func (scheduleJobExecutionRow) TableName() string { return "schedule_job_executions" }

// scheduleJobExecutionStatRow counts the finished executions of one job that
// started in one UTC hour. Rows outlive the 200 executions a job keeps, so the
// dashboard overview stays exact for frequent jobs.
type scheduleJobExecutionStatRow struct {
	JobID      string    `gorm:"column:job_id;primaryKey;size:64"`
	BucketHour time.Time `gorm:"column:bucket_hour;primaryKey"`
	ProjectID  string    `gorm:"column:project_id;size:64;index:idx_schedule_job_execution_stats_project"`
	Finished   int       `gorm:"column:finished;not null;default:0"`
	Success    int       `gorm:"column:success;not null;default:0"`
	Failed     int       `gorm:"column:failed;not null;default:0"`
	Timed      int       `gorm:"column:timed;not null;default:0"`
	DurationMs int64     `gorm:"column:duration_ms;not null;default:0"`
	// Token usage of the AI prompts, priced when each execution finished
	// (the hour mixes models, so it cannot be priced afterwards).
	Metered          int     `gorm:"column:metered;not null;default:0"`
	TokensTotal      int64   `gorm:"column:tokens_total;not null;default:0"`
	TokensInput      int64   `gorm:"column:tokens_input;not null;default:0"`
	TokensOutput     int64   `gorm:"column:tokens_output;not null;default:0"`
	TokensCacheRead  int64   `gorm:"column:tokens_cache_read;not null;default:0"`
	TokensCacheWrite int64   `gorm:"column:tokens_cache_write;not null;default:0"`
	Priced           int     `gorm:"column:priced;not null;default:0"`
	CostUSD          float64 `gorm:"column:cost_usd;not null;default:0"`
}

func (scheduleJobExecutionStatRow) TableName() string { return "schedule_job_execution_stats" }

type sharedScheduleVersionRow struct {
	ID           string     `gorm:"column:id;primaryKey;size:64"`
	SharedTaskID string     `gorm:"column:shared_task_id;size:64;uniqueIndex:idx_shared_schedule_version"`
	Version      int        `gorm:"column:version;uniqueIndex:idx_shared_schedule_version"`
	Payload      []byte     `gorm:"column:payload;type:json"`
	Created      *time.Time `gorm:"column:created_at"`
}

func (sharedScheduleVersionRow) TableName() string { return "shared_schedule_versions" }
