package domain

import (
	"fmt"
	"strings"
)

// ValidateWorkflowRejectTargets checks every failure route (rejectTo and
// reworkTargets): rework goes back along the success path, so every target
// must be a strict ancestor of the node. A target that is missing, the node
// itself, downstream or on another branch is refused, so the LOOP never
// rewinds to a step that has not produced the work being redone.
func ValidateWorkflowRejectTargets(workflow WorkflowDefinition) error {
	names := make(map[string]string, len(workflow.Nodes))
	for _, node := range workflow.Nodes {
		names[node.ID] = node.Name
	}
	label := func(id string) string {
		if name := names[id]; name != "" {
			return name
		}
		return id
	}
	next := make(map[string][]string, len(workflow.Edges))
	for _, edge := range workflow.Edges {
		next[edge.Source] = append(next[edge.Source], edge.Target)
	}
	reaches := func(from, to string) bool {
		seen := map[string]bool{from: true}
		queue := []string{from}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, target := range next[cur] {
				if target == to {
					return true
				}
				if !seen[target] {
					seen[target] = true
					queue = append(queue, target)
				}
			}
		}
		return false
	}
	checkTarget := func(node WorkflowNode, target string) error {
		if _, ok := names[target]; !ok {
			return fmt.Errorf("节点「%s」的失败打回目标 %s 不存在", label(node.ID), target)
		}
		if target == node.ID {
			return fmt.Errorf("节点「%s」不能打回到自己", label(node.ID))
		}
		if !reaches(target, node.ID) {
			return fmt.Errorf("节点「%s」只能打回到上游节点，「%s」不在它的上游", label(node.ID), label(target))
		}
		return nil
	}
	for _, node := range workflow.Nodes {
		rejectTo := strings.TrimSpace(node.RejectTo)
		if rejectTo != "" {
			if err := checkTarget(node, rejectTo); err != nil {
				return err
			}
		}
		if len(node.ReworkTargets) > 0 && rejectTo == "" {
			return fmt.Errorf("节点「%s」配置了 reworkTargets，必须同时配置 rejectTo 作为默认目标", label(node.ID))
		}
		seen := map[string]bool{}
		for _, raw := range node.ReworkTargets {
			target := strings.TrimSpace(raw)
			if target == "" {
				return fmt.Errorf("节点「%s」的 reworkTargets 含空目标", label(node.ID))
			}
			if seen[target] {
				return fmt.Errorf("节点「%s」的 reworkTargets 重复：%s", label(node.ID), target)
			}
			if target == rejectTo {
				return fmt.Errorf("节点「%s」的 reworkTargets 不应重复默认 rejectTo：%s", label(node.ID), target)
			}
			seen[target] = true
			if err := checkTarget(node, target); err != nil {
				return err
			}
		}
	}
	return nil
}
