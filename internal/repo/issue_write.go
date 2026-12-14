package repo

import (
	"context"
	"errors"
	"sort"
	"strings"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
	"gorm.io/gorm"
)

// issueMutation holds the authorization and relationship decisions made by
// the caller. All writers use the same allocation and locking protocol.
type issueMutation struct {
	sync, existingOnly, insertOnly, requireProject bool
	relate                                         func(*domain.Issue, []domain.Issue) error
	write                                          func(*gorm.DB, domain.Issue) error
}

func lockedIssue(db *gorm.DB, id string) (domain.Issue, bool, error) {
	var row issueRow
	err := db.Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return domain.Issue{}, false, nil
	}
	if err != nil {
		return domain.Issue{}, false, err
	}
	var v domain.Issue
	if err := jsonUnmarshal(row.Payload, &v); err != nil {
		return v, false, err
	}
	v.AssigneeUserID = 0
	if row.AssigneeUserID != nil {
		v.AssigneeUserID = *row.AssigneeUserID
	}
	return v, true, nil
}

// The caller holds the store mutex. Resolve defaults before checking out the
// transaction connection. Never call another pooled repository inside it.
func (r *IssuesRepo) mutateIssue(ctx context.Context, v domain.Issue, op issueMutation) error {
	var old domain.Issue
	var exists bool
	var err error
	if !op.insertOnly {
		old, exists, err = lockedIssue(r.DB.WithContext(ctx), v.ID)
		if err != nil {
			return err
		}
	}
	if op.existingOnly && !exists {
		return ErrIssueNotFound
	}
	moving := exists && old.ProjectID != v.ProjectID && strings.TrimSpace(v.ProjectID) != ""
	if !op.sync && !v.TrackerClosed() {
		status, known := domain.NormalizeIssueStatus(v.Status)
		if !known && (!exists || old.Status != v.Status) {
			return apperr.New(apperr.Invalid, "invalid issue status "+status)
		}
		if known {
			v.Status = status
		}
		if exists && v.Status == old.Status && old.Status != "" {
			v.CloseSource = old.CloseSource
		}
	}
	if op.sync && exists && strings.EqualFold(old.Source, "github") && old.Priority != "" {
		v.Priority = old.Priority
	}
	v = r.prepareIssueFields(v, old, exists, op.sync)
	if moving && !old.TrackerNumbered() {
		v.Number = 0
	}
	allocating := v.Number == 0 && (!exists || moving)
	keys := []string{v.ProjectID}
	if moving {
		keys = append(keys, old.ProjectID)
		sort.Strings(keys)
	}
	db := r.DB.WithContext(ctx)
	commit := func(tx *gorm.DB) error {
		item := v
		if allocating || moving || op.requireProject {
			for _, key := range keys {
				var project projectRow
				err := r.locking(tx).Select("id").Where("id = ?", key).Take(&project).Error
				if err != nil && (!errors.Is(err, gorm.ErrRecordNotFound) || (op.requireProject && key == v.ProjectID)) {
					return err
				}
			}
		}
		if !op.insertOnly {
			current, found, err := lockedIssue(r.locking(tx), item.ID)
			if err != nil {
				return err
			}
			if found != exists || (found && (current.ProjectID != old.ProjectID || !current.UpdatedAt.Equal(old.UpdatedAt))) {
				return apperr.New(apperr.Conflict, "需求已更新，请刷新后重试")
			}
			if !op.sync && found && item.ManuallyClosed() && !current.ManuallyClosed() {
				states, err := r.issueDeletionStates(tx, []domain.Issue{current})
				if err != nil {
					return err
				}
				if state := states[item.ID]; state != nil && state.Block != nil {
					return ErrIssueCloseBusy
				}
			}
		}
		if allocating {
			number, err := nextIssueNumber(tx, item.ProjectID)
			if err != nil {
				return err
			}
			item.Number = number
		}
		if op.relate != nil {
			graph, err := r.issueRelationGraph(tx, item.ProjectID)
			if err != nil {
				return err
			}
			if err := op.relate(&item, graph); err != nil {
				return err
			}
		}
		if moving {
			if err := r.unlinkIssue(tx, old.ProjectID, item.ID); err != nil {
				return err
			}
		}
		if op.write != nil {
			return op.write(tx, item)
		}
		if op.existingOnly {
			result := tx.Model(&issueRow{}).Where("id = ?", item.ID).Updates(issueValues(item))
			if result.Error == nil && result.RowsAffected == 0 {
				return ErrIssueNotFound
			}
			return result.Error
		}
		return upsert(tx, "issues", issueValues(item))
	}
	// Some legacy tracker imports predate project rows. In that case there is
	// no project row to lock for the first issue number.
	if allocating && !op.requireProject && r.isMySQL() {
		return serializedMySQLWrite(db, "issue-number:"+v.ProjectID, commit)
	}
	return db.Transaction(commit)
}

// Examine only the small relation projection. Hydrate and update just the
// affected records, under row locks. A missing peer is harmless.
func (r *IssuesRepo) unlinkIssue(tx *gorm.DB, projectID, id string) error {
	graph, err := r.issueRelationGraph(tx, projectID)
	if err != nil {
		return err
	}
	sort.Slice(graph, func(i, j int) bool { return graph[i].ID < graph[j].ID })
	for _, link := range graph {
		if link.ID == id || !domain.DropIssueRelations(&link, id) {
			continue
		}
		other, found, err := lockedIssue(r.locking(tx), link.ID)
		if err != nil {
			return err
		}
		if !found || other.ProjectID != projectID || !domain.DropIssueRelations(&other, id) {
			continue
		}
		if err := tx.Model(&issueRow{}).Where("id = ? AND project_id = ?", other.ID, projectID).Update("payload", mustJSON(other)).Error; err != nil {
			return err
		}
	}
	return nil
}
