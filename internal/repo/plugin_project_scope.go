package repo

import "gorm.io/gorm"

// Check all grants before changing any. Selecting only ID and archive state
// keeps project credentials and unrelated repository settings out of the read.
func (r *ProjectsRepo) lockPluginProjects(tx *gorm.DB, ids []string) error {
	for start := 0; start < len(ids); start += 250 {
		batch := ids[start:min(start+250, len(ids))]
		var found []string
		if err := r.locking(tx).Model(&projectRow{}).Where("id IN ? AND JSON_EXTRACT(payload, '$.archivedAt') IS NULL", batch).Order("id").Pluck("id", &found).Error; err != nil {
			return err
		}
		valid := make(map[string]bool, len(found))
		for _, id := range found {
			valid[id] = true
		}
		for _, id := range batch {
			if !valid[id] {
				return ErrPluginProject
			}
		}
	}
	return nil
}
