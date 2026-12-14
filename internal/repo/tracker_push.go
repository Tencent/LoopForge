package repo

import (
	"context"
	"errors"
	"time"

	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// trackerPushRow is one durable delivery slot per local issue. Never put a
// credential, a description or a remote response in it. The issue's operation
// log retains the actor and outcome across successive submissions.
type trackerPushRow struct {
	IssueID   string `gorm:"column:issue_id;primaryKey;size:64"`
	ProjectID string `gorm:"column:project_id;size:64;index:idx_tracker_push_project"`
	Provider  string `gorm:"column:provider;size:32"`
	ActorID   int64  `gorm:"column:actor_id"`
	Revision  string `gorm:"column:revision;size:64"`
	State     string `gorm:"column:state;size:16"`
	StartedUS int64  `gorm:"column:started_us"`
}

func (trackerPushRow) TableName() string { return "tracker_pushes" }

// Network writes have a 25s deadline. A crashed process cannot hold the slot
// indefinitely. A subsequent attempt always reads the remote state first.
const trackerLeaseUS = (time.Minute / time.Microsecond)

var ErrTrackerBusy = errors.New("a tracker write is already in progress")
var ErrTrackerChanged = errors.New("the tracker or issue has changed")

func (r *IssuesRepo) checkTrackerIdle(tx *gorm.DB, id string) error {
	var count int64
	err := tx.Model(&trackerPushRow{}).Where("issue_id = ? AND state = ? AND started_us > ("+r.dbNowUSSQL()+" - ?)", id, "running", int64(trackerLeaseUS)).Count(&count).Error
	if err != nil {
		return err
	}
	if count != 0 {
		return ErrIssueBusy
	}
	return nil
}

func (r *IssuesRepo) lockedTrackerIssue(tx *gorm.DB, expected domain.Issue) (domain.Issue, error) {
	var row issueRow
	if err := r.locking(tx).Where("id = ? AND project_id = ?", expected.ID, expected.ProjectID).Take(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return domain.Issue{}, ErrTrackerChanged
		}
		return domain.Issue{}, err
	}
	var issue domain.Issue
	if jsonUnmarshal(row.Payload, &issue) != nil || issue.ID != expected.ID || issue.Source != expected.Source || issue.ProjectID != expected.ProjectID || issue.ExternalRef == nil || expected.ExternalRef == nil ||
		issue.ExternalRef.Source != expected.Source || issue.ExternalRef.ExternalID != expected.ExternalRef.ExternalID || issue.ExternalRef.ExternalURL != expected.ExternalRef.ExternalURL {
		return domain.Issue{}, ErrTrackerChanged
	}
	return issue, nil
}

// BeginTrackerPush compares the confirmed snapshot under the issue row lock.
// This short transaction must commit before the caller sends any remote PUT.
func (r *IssuesRepo) BeginTrackerPush(ctx context.Context, expected domain.Issue, actor domain.User, revision string) (int64, error) {
	if len(revision) != 64 || expected.Source == "" || expected.ID == "" || expected.ProjectID == "" {
		return 0, ErrTrackerChanged
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	var started int64
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := r.trackerAccess(tx, expected.ProjectID, actor, true); err != nil {
			return err
		}
		current, err := r.lockedTrackerIssue(tx, expected)
		if err != nil {
			return err
		}
		if current.Title != expected.Title || current.Description != expected.Description || *current.ExternalRef != *expected.ExternalRef {
			return ErrTrackerChanged
		}
		started, err = r.dbNowUS(tx)
		if err != nil {
			return err
		}
		var previous trackerPushRow
		err = r.locking(tx).Where("issue_id = ?", current.ID).Take(&previous).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if previous.State == "running" && started-previous.StartedUS < int64(trackerLeaseUS) {
			return ErrTrackerBusy
		}
		// SQLite has a coarser clock than the lease unit. Never hand a
		// completed lease number to a second request in the same tick.
		if previous.StartedUS >= started {
			started = previous.StartedUS + 1
		}
		row := trackerPushRow{IssueID: current.ID, ProjectID: current.ProjectID, Provider: current.Source, ActorID: actor.ID, Revision: revision, StartedUS: started, State: "running"}
		if err := tx.Save(&row).Error; err != nil {
			return err
		}
		current.AppendOperation(domain.IssueOperation{ActorUserID: actor.ID, Actor: actor.LoginName, Action: "update", Detail: "已确认回写 " + current.ExternalRef.ExternalID})
		return tx.Model(&issueRow{}).Where("id = ?", current.ID).UpdateColumn("payload", mustJSON(current)).Error
	})
	if err != nil {
		return 0, err
	}
	return started, nil
}

// FinishTrackerPush records the verified remote watermark only, preserving
// edits made locally during the call. No response or field body is logged.
func (r *IssuesRepo) FinishTrackerPush(ctx context.Context, expected domain.Issue, actor domain.User, started int64, remote domain.Issue, uncertain bool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	changed := false
	err := r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		current, err := r.lockedTrackerIssue(tx, expected)
		if err != nil {
			return err
		}
		state, detail := "rejected", "回写未完成 "
		if uncertain {
			state, detail = "unknown", "回写结果待重新核对 "
		}
		if remote.ExternalRef != nil {
			if remote.ProjectID != current.ProjectID || remote.ID != current.ID || remote.Source != current.Source || remote.ExternalRef.Source != current.Source || remote.ExternalRef.ExternalID != current.ExternalRef.ExternalID || remote.ExternalRef.ExternalURL != current.ExternalRef.ExternalURL || remote.Title != expected.Title || remote.Description != expected.Description {
				return ErrTrackerChanged
			}
			if !remote.ExternalRef.ExternalRevisionTime().Before(current.ExternalRef.ExternalRevisionTime()) {
				current.ExternalRef = remote.ExternalRef
			} else {
				changed = true
			}
			state, detail = "verified", "已回写并核对 "
			changed = changed || current.Title != remote.Title || current.Description != remote.Description
			if changed {
				detail = "已回写，存在较新改动，请核对 "
			}
		}
		result := tx.Model(&trackerPushRow{}).Where("issue_id = ? AND started_us = ? AND actor_id = ? AND state = ?", current.ID, started, actor.ID, "running").UpdateColumn("state", state)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return ErrTrackerChanged
		}
		current.AppendOperation(domain.IssueOperation{ActorUserID: actor.ID, Actor: actor.LoginName, Action: "update", Detail: detail + current.ExternalRef.ExternalID})
		current.UpdatedAt = time.Now().UTC()
		return tx.Model(&issueRow{}).Where("id = ?", current.ID).Updates(map[string]any{"payload": mustJSON(current), "updated_at": current.UpdatedAt}).Error
	})
	if err == nil && changed {
		return ErrTrackerChanged
	}
	return err
}
