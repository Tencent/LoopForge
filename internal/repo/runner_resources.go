package repo

import (
	"agentflow/internal/domain"
	"time"
)

// A pending record is committed before dispatch. A lost control connection
// cannot turn an unknown outcome into a successful cleanup.
type RunnerResourceEvent struct {
	ID        uint64    `gorm:"primaryKey;autoIncrement" json:"id"`
	RunnerID  string    `gorm:"size:128;index:idx_resource_history,priority:1" json:"runnerId"`
	OwnerID   int64     `json:"-"`
	UserID    int64     `json:"userId"`
	RunID     string    `gorm:"size:64" json:"runId"`
	Action    string    `gorm:"size:24" json:"action"`
	Outcome   string    `gorm:"size:24" json:"outcome"`
	CreatedAt time.Time `gorm:"index:idx_resource_history,priority:2" json:"at"`
}

func (r *RunnersRepo) StartResourceAction(event *RunnerResourceEvent) error {
	event.Outcome = "pending"
	return r.DB.Create(event).Error
}
func (r *RunnersRepo) FinishResourceAction(id uint64, outcome string) error {
	return r.DB.Model(&RunnerResourceEvent{}).Where("id = ?", id).Update("outcome", outcome).Error
}
func (r *RunnersRepo) ResourceEvents(id string, owner int64) ([]RunnerResourceEvent, error) {
	events := []RunnerResourceEvent{}
	err := r.DB.Where("runner_id = ? AND owner_id = ?", id, owner).Order("created_at DESC, id DESC").Limit(100).Find(&events).Error
	return events, err
}

// Query active work only. No task payloads or credentials are exposed to clients.
func (r *RunnersRepo) ResourceTasks(runner string) ([]domain.RunnerTask, error) {
	var rows []struct{ RunID, Status, Action string }
	err := r.DB.Model(&runnerTaskRow{}).Select(r.taskRunIDExpr()+" AS run_id, status, "+r.taskActionExpr()+" AS action").Where("runner_id = ? AND status IN ?", runner, liveTaskStates()).Find(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make([]domain.RunnerTask, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.RunnerTask{RunID: row.RunID, Status: row.Status, Action: row.Action})
	}
	return out, nil
}
