package repo

import "slices"

// ProjectNames is a scoped label lookup. Callers must first restrict IDs to
// resources the current user can manage. No membership or config hydration.
func (r *ProjectsRepo) ProjectNames(ids []string) (map[string]string, error) {
	names := make(map[string]string, len(ids))
	for chunk := range slices.Chunk(ids, 250) {
		var rows []projectRow
		if err := r.DB.Select("id", "name").Where("id IN ?", chunk).Find(&rows).Error; err != nil {
			return nil, err
		}
		for _, row := range rows {
			names[row.ID] = row.Name
		}
	}
	return names, nil
}
