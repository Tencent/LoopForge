package repo

import (
	"encoding/json"
	"sync/atomic"
	"time"

	"agentflow/internal/domain"
)

type analyticsUsageMessage struct {
	Index     int                `json:"index"`
	CreatedAt time.Time          `json:"createdAt"`
	StartedAt *time.Time         `json:"startedAt"`
	Usage     *domain.TokenUsage `json:"usage"`
}

type analyticsUsageRow struct {
	ID       string
	Messages []byte
	Compact  bool
}

var noAnalyticsUsageProjection atomic.Bool

// Project the same compact fields for rows-only sessions. The binary payload
// is converted to UTF-8 before MySQL's JSON functions inspect it.
func (r *AnalyticsRepo) assistantUsageProjection(legacy string) string {
	expr := `(SELECT json_group_array(json_object('index',m.position,'createdAt',json_extract(CAST(m.payload AS TEXT),'$.createdAt'),'startedAt',json_extract(CAST(m.payload AS TEXT),'$.startedAt'),'usage',json_extract(CAST(m.payload AS TEXT),'$.usage'))) FROM assistant_messages m WHERE m.session_id=s.id AND json_extract(CAST(m.payload AS TEXT),'$.role')='assistant')`
	if r.isMySQL() {
		expr = `(SELECT COALESCE(JSON_ARRAYAGG(JSON_OBJECT('index',m.position,'createdAt',JSON_EXTRACT(CONVERT(m.payload USING utf8mb4),'$.createdAt'),'startedAt',JSON_EXTRACT(CONVERT(m.payload USING utf8mb4),'$.startedAt'),'usage',JSON_EXTRACT(CONVERT(m.payload USING utf8mb4),'$.usage'))),JSON_ARRAY()) FROM assistant_messages m WHERE m.session_id=s.id AND JSON_UNQUOTE(JSON_EXTRACT(CONVERT(m.payload USING utf8mb4),'$.role'))='assistant')`
	}
	const compact = "JSON_EXTRACT(s.payload,'$._messageRowsV2') IS NOT NULL"
	return "s.id," + compact + " AS compact,CASE WHEN " + compact + " THEN " + expr + " ELSE " + legacy + " END AS messages"
}

// Project only reply timestamps and usage, never content or tool output.
// MySQL 5.7 lacks JSON_TABLE; its read-only fallback reads bounded batches.
func (r *AnalyticsRepo) analyticsSessionUsage(ids []string, visit func(string, []analyticsUsageMessage)) error {
	for start := 0; start < len(ids); start += 100 {
		batch := ids[start:min(start+100, len(ids))]
		var rows []analyticsUsageRow
		projected := !noAnalyticsUsageProjection.Load()
		if projected {
			expr := `(SELECT json_group_array(json_object('index',CAST(m.key AS INTEGER),'createdAt',json_extract(m.value,'$.createdAt'),'startedAt',json_extract(m.value,'$.startedAt'),'usage',json_extract(m.value,'$.usage'))) FROM json_each(s.payload,'$.messages') m WHERE json_extract(m.value,'$.role')='assistant')`
			if r.isMySQL() {
				expr = `(SELECT COALESCE(JSON_ARRAYAGG(JSON_OBJECT('index',m.pos-1,'createdAt',JSON_EXTRACT(s.payload,CONCAT('$.messages[',m.pos-1,'].createdAt')),'startedAt',JSON_EXTRACT(s.payload,CONCAT('$.messages[',m.pos-1,'].startedAt')),'usage',JSON_EXTRACT(s.payload,CONCAT('$.messages[',m.pos-1,'].usage')))),JSON_ARRAY()) FROM JSON_TABLE(s.payload,'$.messages[*]' COLUMNS(pos FOR ORDINALITY,role VARCHAR(32) PATH '$.role')) m WHERE m.role='assistant')`
			}
			err := r.DB.Table("assistant_sessions s").Select(r.assistantUsageProjection(expr)).Where("s.id IN ?", batch).Scan(&rows).Error
			if err != nil {
				if !r.isMySQL() || !summaryProjectionUnsupported(err) {
					return err
				}
				noAnalyticsUsageProjection.Store(true)
				projected = false
			}
		}
		if !projected {
			rows = nil
			if err := r.DB.Table("assistant_sessions s").Select(r.assistantUsageProjection("JSON_EXTRACT(s.payload,'$.messages')")).Where("s.id IN ?", batch).Scan(&rows).Error; err != nil {
				return err
			}
		}
		for _, row := range rows {
			var messages []analyticsUsageMessage
			if len(row.Messages) > 0 {
				if projected || row.Compact {
					if err := json.Unmarshal(row.Messages, &messages); err != nil {
						return err
					}
				} else {
					var full []domain.AssistantMessage
					if err := json.Unmarshal(row.Messages, &full); err != nil {
						return err
					}
					for i, m := range full {
						if m.Role == "assistant" {
							messages = append(messages, analyticsUsageMessage{Index: i, CreatedAt: m.CreatedAt, StartedAt: m.StartedAt, Usage: m.Usage})
						}
					}
				}
			}
			visit(row.ID, messages)
		}
	}
	return nil
}

func accumulateSessionUsage(out *domain.AnalyticsSessionUsage, usage *domain.TokenUsage, undated bool) {
	if undated {
		out.UndatedReplies++
	}
	if usage == nil {
		out.MissingReplies++
		return
	}
	out.ReportedReplies++
	total := usage.TotalTokens
	if total == 0 {
		total = usage.InputTokens + usage.OutputTokens
	}
	out.Tokens += total
	out.InputTokens += usage.InputTokens
	out.OutputTokens += usage.OutputTokens
	out.CacheReadTokens += usage.CacheReadTokens
	out.CacheWriteTokens += usage.CacheWriteTokens
}
