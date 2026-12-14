package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

const (
	gateResultArtifactName = "__agentflow_gate_result"
	gateMissingRetryMarker = "__agentflow_missing_gate_result__"
)

type verificationRun struct {
	gate      domain.VerificationGate
	onFailure string
}

func gateResultPath(nodeID string, attempt int) string {
	return filepath.ToSlash(filepath.Join(".agentflow", "gate-results", safeRunnerPath(nodeID), fmt.Sprintf("attempt-%d.json", attempt)))
}

func gateResultContract(path string) domain.ArtifactContract {
	return domain.ArtifactContract{Name: gateResultArtifactName, Path: path, MediaType: "application/json", Required: false}
}

func clearGateResult(workspace, path string) error {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	return os.RemoveAll(filepath.Join(workspace, filepath.FromSlash(path)))
}

func readGateResult(workspace, path string) (*domain.GateResult, error) {
	return readGateResultFrom(workspaceOutputs(workspace), path)
}

func readGateResultFrom(outputs nodeOutputs, path string) (*domain.GateResult, error) {
	raw, err := outputs.readFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var result domain.GateResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("submit_gate_result payload is invalid: %w", err)
	}
	result.Decision = strings.ToLower(strings.TrimSpace(result.Decision))
	result.Target = strings.TrimSpace(result.Target)
	result.Reason = strings.TrimSpace(result.Reason)
	result.ActionRequired = strings.TrimSpace(result.ActionRequired)
	result.Summary = strings.TrimSpace(result.Summary)
	switch result.Decision {
	case "pass", "rework", "fail", "human":
	default:
		return nil, fmt.Errorf("submit_gate_result decision %q is invalid", result.Decision)
	}
	if result.Target != "" && result.Decision != "rework" {
		return nil, fmt.Errorf("submit_gate_result target is only valid with rework")
	}
	if result.Reason == "" {
		return nil, fmt.Errorf("submit_gate_result reason is required")
	}
	if result.Decision == "human" && result.ActionRequired == "" {
		return nil, fmt.Errorf("submit_gate_result actionRequired is required for human decisions")
	}
	if len(result.Route) > 0 && result.Decision != "pass" && result.Decision != "human" {
		return nil, fmt.Errorf("submit_gate_result route is only valid with pass or human decisions")
	}
	if len(result.Reason) > 4000 || len(result.ActionRequired) > 4000 || len(result.Summary) > 4000 || len(result.Findings) > 50 {
		return nil, fmt.Errorf("submit_gate_result exceeds size limits")
	}
	for _, finding := range result.Findings {
		if strings.TrimSpace(finding.Title) == "" || len(finding.Title) > 500 || len(finding.Severity) > 64 || len(finding.Evidence) > 4000 {
			return nil, fmt.Errorf("submit_gate_result contains an invalid finding")
		}
	}
	return &result, nil
}

// reworkTargetIDs returns the node's default target followed by every extra
// target the agent may choose, de-duplicated in declaration order.
func reworkTargetIDs(node domain.WorkflowNode) []string {
	out := make([]string, 0, 1+len(node.ReworkTargets))
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		for _, existing := range out {
			if existing == id {
				return
			}
		}
		out = append(out, id)
	}
	add(node.RejectTo)
	for _, id := range node.ReworkTargets {
		add(id)
	}
	return out
}

func reworkTargetAllowed(node domain.WorkflowNode, target string) bool {
	target = strings.TrimSpace(target)
	for _, id := range reworkTargetIDs(node) {
		if id == target {
			return true
		}
	}
	return false
}

// applyGateResult maps an Agent terminal decision onto the engine's failure
// pipeline. A rework decision may name one of the node's reworkTargets; when
// the node has more than one allowed target the agent must choose explicitly.
// A missing or unknown target degrades to a terminal fail instead of routing
// work to an unapproved upstream step.
func applyGateResult(result *domain.GateResult, node domain.WorkflowNode) (error, string, bool) {
	if result == nil {
		return nil, "", false
	}
	switch result.Decision {
	case "pass":
		return nil, "", false
	case "rework":
		targets := reworkTargetIDs(node)
		if len(targets) == 0 {
			return fmt.Errorf("agent requested rework but this node has no rework target (rejectTo); treated as fail: %s", result.Reason), "fail", false
		}
		target := strings.TrimSpace(result.Target)
		if target == "" {
			if len(targets) > 1 {
				return fmt.Errorf("agent requested rework but did not choose a target; allowed: %s; treated as fail: %s", strings.Join(targets, ", "), result.Reason), "fail", false
			}
			target = targets[0]
		}
		if !reworkTargetAllowed(node, target) {
			return fmt.Errorf("agent requested rework to %q which is not an allowed target; allowed: %s; treated as fail: %s", target, strings.Join(targets, ", "), result.Reason), "fail", false
		}
		message := fmt.Sprintf("agent requested upstream rework to %s: %s", target, result.Reason)
		if action := strings.TrimSpace(result.ActionRequired); action != "" {
			message += "；要求：" + action
		}
		return fmt.Errorf("%s", message), "reject", true
	case "fail":
		return fmt.Errorf("agent submitted terminal failure: %s", result.Reason), "fail", false
	case "human":
		return fmt.Errorf("agent requested human confirmation: %s", result.Reason), "human", false
	default:
		return fmt.Errorf("unsupported agent terminal decision %q", result.Decision), "fail", false
	}
}

func appendSubmitGateInstruction(lang locale.Language, prompt, targets string, retry bool) string {
	targets = strings.TrimSpace(targets)
	if lang == locale.English {
		const tool = "Call submit_gate_result from the agentflow-gate MCP server. The tool may be listed as mcp__agentflow-gate__submit_gate_result, agentflow-gate_submit_gate_result, or agentflow-gate-submit_gate_result. If necessary, list the server's tools to locate it. Some CLIs load MCP configuration from HOME."
		if retry {
			return "The node has no valid terminal result. Resume only to submit the result. " + tool +
				" Submit pass, rework, fail, or human with a specific reason in English. For human, also describe the required decision in actionRequired. For pass or human, include route labels if applicable. The node completes when the call succeeds."
		}
		rework := "- rework: unavailable because this node has no rework target. Choose fail if the run must stop."
		if targets != "" {
			rework = fmt.Sprintf("- rework: an upstream problem requires changes. Set target to one of: %s. The field may be omitted only when exactly one target is listed. The platform reruns that node.", targets)
		}
		return strings.TrimRight(prompt, "\n") + fmt.Sprintf(`

# Submit the node result

%s Submit exactly one terminal decision:
- pass: the task completed successfully. Include a route when applicable.
%s
- fail: the task cannot be completed or encountered an unrecoverable error. The run stops without upstream rework.
- human: a person must make a decision or verify the result. State what they need to confirm in actionRequired. An optional route takes effect after approval and is discarded if the task is sent back for rework.

Base the decision on what actually happened. Provide a factual reason in English. For rework, use target for the chosen upstream step and actionRequired for the required changes. Include findings and evidence where relevant. A successful tool call is required even when you also provide a report. If there is no custom deliverable file and the result cites the knowledge base, give the full conclusion with its [[knowledge:<id>]] citations in the final reply.
`, tool, rework)
	}
	if retry {
		return "刚才没有收到有效的节点终态。不要重复执行任务，也不要只输出文字；请立刻调用 MCP 服务 agentflow-gate 的工具 submit_gate_result（不同 CLI 中可能带服务前缀，如 mcp__agentflow-gate__submit_gate_result、agentflow-gate_submit_gate_result 或 Cursor 中的 agentflow-gate-submit_gate_result），提交 pass、rework、fail 或 human 之一以及具体 reason。选择 pass 或 human 时可在 route 中提交路由标签。选择 human 时还必须填写 actionRequired，明确需要人工确认什么。工具列表里没直接看到时，先列出 MCP 服务 agentflow-gate 的工具再调用；不要根据进程命令行有没有 --mcp-config 判断工具是否存在，部分 CLI 从 HOME 下的配置文件加载 MCP。只有工具调用成功才算完成本节点。"
	}
	reworkInstruction := "- rework：本节点没有配置返工目标，不可选择；需要直接终止时请选择 fail；"
	if targets != "" {
		reworkInstruction = fmt.Sprintf("- rework：存在应由上游节点返工的问题；平台会自动打回。必须用 target 指定目标，可选：%s；只有一个目标时可省略。", targets)
	}
	return strings.TrimRight(prompt, "\n") + fmt.Sprintf(`

# 必须提交节点终态

完成任务后必须调用 MCP 服务 agentflow-gate 提供的工具 submit_gate_result（不同 CLI 中可能带服务前缀，如 mcp__agentflow-gate__submit_gate_result、agentflow-gate_submit_gate_result 或 Cursor 中的 agentflow-gate-submit_gate_result，请以当前工具列表中的实际名称为准），提交唯一终态：
- pass：任务正常完成；平台会按 route（如有）自动流转到下游节点；
%s
- fail：本节点无法完成或出现不可恢复错误；平台会直接标记失败，不打回上游；
- human：无法可靠自动判断，或必须由人决策；平台会暂停并等待人工确认，此时 actionRequired 必填，必须明确说明需要人确认或决定什么。可以同时提交 route；人工批准后才会按该 route 流转，打回上游则丢弃该 route。

必须根据当前真实情况选择，不要把 fail 当成 rework，也不要用 human 掩盖明确失败。reason 必须解释作出该终态的事实依据；rework 用 target 选择上游节点，可用 actionRequired 写清返工要求；可附带 findings 和 evidence。不要用报告文本或最终回复代替工具调用。若节点未配置自定义交付物文件且结论引用了知识库，请将含 [[knowledge:<id>]] 标记的完整结论作为最终回复输出，不要在提交终态后仅回复简短确认语覆盖前文。只有该工具调用成功，本节点才算完成。`, reworkInstruction)
}
