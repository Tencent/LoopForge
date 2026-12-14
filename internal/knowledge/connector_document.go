package knowledge

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"agentflow/internal/apperr"
	"agentflow/internal/domain"
)

// documentProvider adapts native knowledge APIs to the same read-only tools.
// Scope rules and upstream I/O belong to the provider. WeKnora speaks its own
// MCP protocol and does not need this translation.
type documentProvider interface {
	Type() string
	toolSources(context.Context, SourceScope) ([]Source, func(string) bool, error)
	execListDocs(context.Context, string, string, int, int, SourceScope) (CallResult, error)
	execSearch(context.Context, string, []string, int, SourceScope) (CallResult, error)
	execReadDoc(context.Context, string, int, int, string, SourceScope) (CallResult, error)
}

func callDocumentTool(ctx context.Context, c documentProvider, spec ConnectorSpec, label, tool string, args map[string]any, scope SourceScope) (CallResult, error) {
	if args == nil {
		args = map[string]any{}
	}
	started := time.Now()
	res, err := dispatchDocumentTool(ctx, c, label, tool, args, scope)
	if res.LatencyMs == 0 {
		res.LatencyMs = time.Since(started).Milliseconds()
	}
	logKnowledgeDebugCall(spec, "upstream_"+c.Type(), strings.TrimSpace(tool), scope, args, res, err)
	return res, err
}

func dispatchDocumentTool(ctx context.Context, c documentProvider, label string, tool string, args map[string]any, scope SourceScope) (CallResult, error) {
	switch strings.TrimSpace(tool) {
	case WeKnoraToolListKnowledgeBases:
		started := time.Now()
		cctx, cancel := context.WithTimeout(ctx, CallTimeout)
		defer cancel()
		sources, allows, err := c.toolSources(cctx, scope)
		if err != nil {
			return CallResult{Status: domain.KnowledgeStatusUnavailable, LatencyMs: time.Since(started).Milliseconds()}, err
		}
		return buildListKBsResult(sources, allows, started)
	case WeKnoraToolListDocuments:
		kbID := strings.TrimSpace(argString(args["knowledge_base_id"]))
		keyword := strings.TrimSpace(argString(args["keyword"]))
		page := argInt(args["page"], 1)
		pageSize := argInt(args["page_size"], 20)
		return c.execListDocs(ctx, kbID, keyword, page, pageSize, scope)
	case WeKnoraToolSearchKnowledge:
		query := strings.TrimSpace(argString(args["query"]))
		if query == "" {
			return CallResult{Status: domain.KnowledgeStatusUnavailable}, apperr.New(apperr.Invalid, "query 不能为空")
		}
		reqIDs := extractSearchKBIDs(args)
		limit := argInt(args["limit"], 10)
		if limit <= 0 || limit > 30 {
			limit = 10
		}
		return c.execSearch(ctx, query, reqIDs, limit, scope)
	case WeKnoraToolReadDocument:
		docID := extractReadDocID(args)
		offset := argInt(args["offset"], 0)
		limit := argInt(args["limit"], 20)
		query := strings.TrimSpace(argString(args["query"]))
		return c.execReadDoc(ctx, docID, offset, limit, query, scope)
	default:
		return CallResult{Status: domain.KnowledgeStatusUnavailable}, apperr.New(apperr.Invalid, fmt.Sprintf("%s连接器不支持只读工具 %q", label, tool))
	}
}

func documentStatus(count int) string {
	if count == 0 {
		return domain.KnowledgeStatusEmpty
	}
	return domain.KnowledgeStatusHit
}

func documentPage[T any](docs []T, page, size int, started time.Time, label func(T) string) (CallResult, error) {
	rows, total, page, size := paginateSlice(docs, page, size)
	var targets []string
	for _, doc := range rows {
		if len(targets) >= maxKnowledgeReadTargets {
			break
		}
		if t := clipCatalogText(label(doc), 120); t != "" {
			targets = append(targets, t)
		}
	}
	data, err := json.Marshal(map[string]any{"documents": rows, "total": total, "page": page, "pageSize": size})
	return CallResult{Status: documentStatus(len(rows)), Text: string(data), Hits: len(rows), Targets: targets, LatencyMs: time.Since(started).Milliseconds()}, err
}

func documentMatches[T any](query, mode string, results []T, evidence []domain.KnowledgeEvidence, started time.Time) (CallResult, error) {
	var targets []string
	seen := make(map[string]bool)
	for _, ev := range evidence {
		if len(targets) >= maxKnowledgeReadTargets {
			break
		}
		label := clipCatalogText(firstNonEmpty(ev.FileName, ev.Title, ev.DocumentID), 120)
		if label != "" && !seen[label] {
			seen[label] = true
			targets = append(targets, label)
		}
	}
	status := documentStatus(len(results))
	data, err := json.Marshal(map[string]any{"query": query, "mode": mode, "status": status, "results": results})
	return CallResult{Status: status, Text: string(data), Hits: len(results), Targets: targets, Evidences: evidence, Citeable: true, LatencyMs: time.Since(started).Milliseconds()}, err
}
