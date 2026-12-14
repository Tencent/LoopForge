package repo

import "context"

// Match visibleProjectIDSet for badge candidates, without loading project
// configuration, credentials, member rosters or unrelated projects.
func (r *ProjectsRepo) ApprovalProjectAccess(ctx context.Context, userID int64, ids []string) (map[string]bool, error) {
	allowed := map[string]bool{}
	for i := 0; i < len(ids); i += 500 {
		var found []string
		err := r.DB.WithContext(ctx).Table("projects").Where("id IN ?", ids[i:min(i+500, len(ids))]).
			Where("JSON_EXTRACT(payload, '$.archivedAt') IS NULL").
			Where("(owner_user_id = ? OR EXISTS (SELECT 1 FROM project_members m WHERE m.project_id=projects.id AND m.user_id=?) OR (COALESCE(owner_user_id,0)=0 AND NOT EXISTS (SELECT 1 FROM project_members m WHERE m.project_id=projects.id)))", userID, userID).
			Pluck("id", &found).Error
		if err != nil {
			return nil, err
		}
		for _, id := range found {
			allowed[id] = true
		}
	}
	return allowed, nil
}
