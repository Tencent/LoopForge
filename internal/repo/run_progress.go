package repo

import (
	"fmt"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// The two progress tables have the same projection. Keep their writes in
// persistRun's transaction, in producer order, and below driver limits.
// An individual large record still gets a statement of its own.
func writeProgressRows[T any](tx *gorm.DB, table, runID string, cursor int64, records []T, sequence func(*T) int64) error {
	const maxRows, maxBytes = 100, 512 << 10
	if len(records) == 0 {
		return nil
	}
	type row struct {
		RunID   string
		Seq     int64
		Payload []byte
	}
	rows := make([]row, 0, min(len(records), maxRows))
	size := 0
	flush := func() error {
		if len(rows) == 0 {
			return nil
		}
		conflict := clause.OnConflict{
			Columns:   []clause.Column{{Name: "run_id"}, {Name: "seq"}},
			DoUpdates: clause.AssignmentColumns([]string{"payload"}),
		}
		if err := tx.Table(table).Clauses(conflict).Create(&rows).Error; err != nil {
			return fmt.Errorf("%s write: %w", table, err)
		}
		clear(rows)
		rows = rows[:0]
		size = 0
		return nil
	}
	for i := range records {
		seq := sequence(&records[i])
		if seq == 0 || seq <= cursor {
			continue
		}
		data := mustJSON(&records[i])
		if len(rows) == maxRows || size+len(data) > maxBytes {
			if err := flush(); err != nil {
				return err
			}
		}
		rows = append(rows, row{RunID: runID, Seq: seq, Payload: data})
		size += len(data)
	}
	return flush()
}
