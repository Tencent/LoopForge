package runeval

import (
	"encoding/json"
	"fmt"
	"strings"

	"agentflow/internal/domain"
)

func englishPrompt(policy domain.RunEvalPolicy, facts domain.RunEvalFacts) (string, string) {
	var b strings.Builder
	b.WriteString("You evaluate a LoopForge LOOP run from its structured facts and trace digest. Write the findings, summary and recommendations in English. Return a single JSON object and no Markdown.\n")
	scores := make(map[string]int, len(policy.Dimensions))
	for _, dim := range policy.Dimensions {
		scores[dim.ID] = 0
	}
	example, _ := json.Marshal(map[string]any{"dimensions": scores, "findings": []domain.RunEvalFinding{{Severity: "warn", Dimension: "control"}}, "summary": "", "recommendations": []domain.RunEvalRecommendation{}})
	b.Write(example)
	fmt.Fprintf(&b, "\nThe passing threshold is %d. Score every dimension with an integer from 0 to 100. The server computes the weighted score.\n", policy.Threshold)
	b.WriteString(`Use info, warn, or error for finding severity. Cite a concrete nodeId and trace sequence or event. Start the summary with the outcome and the most consequential problem or next action. Recommendations may be empty. Give each one a plain-language title and rationale.
For an applicable recommendation use actual targetId and nodeId values from the facts, with complete changes. For a workflow use update_node and set only maxAttempts, maxReworks, onFailure or retryStrategy. For a role use append_task_prompt with the full text, upsert_gate with the complete gate, or remove_gate with gate.id. Do not rewrite an entire LOOP or role, edit edges, or delete nodes. If no executable action is justified, provide only the title, rationale and relevant nodeId.
Dimensions:
`)
	defaults := domain.DefaultRunEvalPolicy().Dimensions
	translations := [][2]string{
		{"Control flow", "Did nodes loop or repeat rework? Did attempts or reworks exceed configured limits?"},
		{"Latency and waiting", "Did one node use most of the time? Does wall time substantially exceed execution time due to idle time or queuing?"},
		{"Tool efficiency", "Did tools fail repeatedly, read the same material without progress, or run without producing results?"},
		{"Token efficiency", "Are tokens concentrated in one node, or are large inputs rarely cached?"},
		{"Error recovery", "Did errors or gate failures recur without a meaningful correction?"},
		{"Delivery completeness", "Did the run succeed with all expected outputs and verification or delivery signals?"},
	}
	for _, dim := range policy.Dimensions {
		for i, def := range defaults {
			if dim.ID != def.ID {
				continue
			}
			if dim.Name == def.Name {
				dim.Name = translations[i][0]
			}
			if dim.Question == def.Question {
				dim.Question = translations[i][1]
			}
			break
		}
		fmt.Fprintf(&b, "- %s (%s, weight %d): %s\n", dim.ID, dim.Name, dim.Weight, dim.Question)
	}
	raw, _ := json.Marshal(facts)
	return b.String(), "Evaluate this LOOP run. facts=" + string(raw)
}
