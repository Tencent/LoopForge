package repo

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"agentflow/internal/domain"
)

var ErrSharedScheduleReferences = errors.New("共享任务引用资产不可用")

// sharedScheduleAssets resolves only the direct references of a shared
// schedule. Nested dependencies remain owned by the referenced asset's
// existing resolver and are intentionally not pinned into the schedule.
func (r *CatalogRepo) sharedScheduleAssets(refs []domain.AssistantReference) ([]domain.SharedScheduleAsset, error) {
	refs, err := r.directScheduleReferences(refs)
	if err != nil {
		return nil, err
	}
	out := make([]domain.SharedScheduleAsset, 0, len(refs))
	for _, ref := range refs {
		_, shared, found := r.sharedScheduleReference(ref)
		if !found || !shared {
			return nil, fmt.Errorf("%w：%s/%s 不存在或尚未共享", ErrSharedScheduleReferences, ref.Type, ref.ID)
		}
		out = append(out, domain.SharedScheduleAsset{Type: ref.Type, ID: ref.ID, ProjectID: ref.ProjectID})
	}
	return out, nil
}

func (r *CatalogRepo) directScheduleReferences(refs []domain.AssistantReference) ([]domain.AssistantReference, error) {
	if len(refs) > 12 {
		return nil, fmt.Errorf("%w：最多引用 12 个资产", ErrSharedScheduleReferences)
	}
	out := make([]domain.AssistantReference, 0, len(refs))
	seen := map[string]bool{}
	for _, raw := range refs {
		ref := domain.AssistantReference{Type: strings.TrimSpace(raw.Type), ID: strings.TrimSpace(raw.ID)}
		if ref.Type != "agent" && ref.Type != "skill" && ref.Type != "sop" {
			return nil, fmt.Errorf("%w：%s 不支持随 AI 定时任务共享", ErrSharedScheduleReferences, ref.Type)
		}
		key := ref.Type + "/" + ref.ID
		if seen[key] {
			continue
		}
		canonical, _, found := r.sharedScheduleReference(ref)
		if ref.ID == "" || !found {
			return nil, fmt.Errorf("%w：%s 不存在", ErrSharedScheduleReferences, key)
		}
		seen[key] = true
		out = append(out, canonical)
	}
	return out, nil
}

// shareScheduleReference delegates the next dependency boundary to the
// referenced asset's sharing path. The caller supplies the publish transaction.
func (r *CatalogRepo) shareScheduleReference(ref domain.AssistantReference, projectID string) error {
	canonical, shared, found := r.sharedScheduleReference(ref)
	if !found {
		return fmt.Errorf("%w：%s/%s 不存在", ErrSharedScheduleReferences, ref.Type, ref.ID)
	}
	// An owner republishing an older shared LOOP may still need to share its
	// direct roles. Reusing another project's LOOP must not change its assets.
	if shared && (ref.Type != "sop" || canonical.ProjectID != projectID) {
		return nil
	}
	if canonical.ProjectID != projectID {
		return fmt.Errorf("%w：%s/%s 不属于当前项目且尚未共享", ErrSharedScheduleReferences, ref.Type, ref.ID)
	}
	var err error
	switch ref.Type {
	case "agent":
		err = r.ShareAgent(ref.ID)
	case "skill":
		err = r.ShareSkill(ref.ID)
	case "sop":
		err = r.ShareWorkflow(ref.ID)
	default:
		return fmt.Errorf("%w：%s 不支持随 AI 定时任务共享", ErrSharedScheduleReferences, ref.Type)
	}
	if err != nil {
		return fmt.Errorf("%w：共享 %s/%s 失败：%w", ErrSharedScheduleReferences, ref.Type, ref.ID, err)
	}
	return nil
}

// Resolve direct references through the same catalog records used by chat.
// Template-internal roles and skills are resolved by the LOOP engine, not here.
func (r *CatalogRepo) sharedScheduleReference(ref domain.AssistantReference) (domain.AssistantReference, bool, bool) {
	ref = domain.AssistantReference{Type: strings.TrimSpace(ref.Type), ID: strings.TrimSpace(ref.ID)}
	switch ref.Type {
	case "agent":
		v, ok := r.Agent(ref.ID)
		ref.Name, ref.ProjectID = v.Name, v.ProjectID
		return ref, v.Shared, ok
	case "skill":
		v, ok := r.Skill(ref.ID)
		ref.Name, ref.ProjectID = v.Name, v.ProjectID
		return ref, v.Shared, ok
	case "sop":
		v, ok := r.Workflow(ref.ID)
		ref.Name, ref.ProjectID = v.Name, v.ProjectID
		return ref, v.Shared || v.Generic, ok
	default:
		return ref, false, false
	}
}

// ValidateSharedScheduleAssets rechecks current permissions against the
// version's direct references. Nested dependencies remain governed by the
// referenced asset's own resolver.
func (r *CatalogRepo) ValidateSharedScheduleAssets(v domain.SharedScheduleVersion) error {
	assets, err := r.sharedScheduleAssets(v.References)
	if err != nil {
		return err
	}
	if len(assets) != len(v.Assets) {
		return fmt.Errorf("%w：直接引用列表与共享版本不一致", ErrSharedScheduleReferences)
	}
	for _, asset := range assets {
		if !slices.Contains(v.Assets, asset) {
			return fmt.Errorf("%w：%s/%s 的归属已变更，请发布新版本", ErrSharedScheduleReferences, asset.Type, asset.ID)
		}
	}
	return nil
}

// PreviewSharedSchedulePublish performs a read-only preflight of the exact
// sharing side effects and blocking dependencies that PublishSharedSchedule
// would encounter, without mutating any catalog record. Every dependency
// boundary is resolved the way the publish shares it: direct references, then
// the catalog's own sharing paths for roles (their rules and skills) and LOOPs
// (their roles). Publishing replays the same resolution in its transaction and
// refuses a pin that differs, so the preview can only be stale in time.
func (r *CatalogRepo) PreviewSharedSchedulePublish(jobID, projectID string) (domain.SharedSchedulePublishPreview, error) {
	job, ok := r.ScheduleJob(jobID)
	if !ok {
		return domain.SharedSchedulePublishPreview{}, fmt.Errorf("定时任务不存在")
	}
	return r.previewSharedSchedulePublish(jobID, projectID, domain.SharedScheduleVersion{References: job.References})
}

// prepareSharedSchedulePublish is the preflight the publish path enforces. It
// runs inside PublishSharedSchedule's transaction, on the catalog bound to that
// transaction, so the assets it resolves are exactly the records the sharing
// writes will touch; the caller then refuses a publish whose pinned manifest
// disagrees with PinnedAssets.
func (r *CatalogRepo) prepareSharedSchedulePublish(jobID, projectID string, direct domain.SharedScheduleVersion) (domain.SharedSchedulePublishPreview, error) {
	return r.previewSharedSchedulePublish(jobID, projectID, direct)
}

// previewSharedSchedulePublish resolves the sharing side effects and blocking
// dependencies of publishing a job as a shared version. It shares the API
// preflight and the publish path: every blocker refuses a publish before any
// asset is shared, and PinnedAssets is the manifest a publish based on it may
// pin.
func (r *CatalogRepo) previewSharedSchedulePublish(jobID, projectID string, direct domain.SharedScheduleVersion) (domain.SharedSchedulePublishPreview, error) {
	out := domain.SharedSchedulePublishPreview{
		AutoShared:    []domain.SharedSchedulePublishAsset{},
		AlreadyShared: []domain.SharedSchedulePublishAsset{},
		Blockers:      []domain.SharedSchedulePublishBlocker{},
	}
	job, ok := r.ScheduleJob(jobID)
	if !ok {
		return out, fmt.Errorf("定时任务不存在")
	}
	if !job.SkipDispatch || strings.TrimSpace(job.SharedTaskID) != "" || job.ProjectID != projectID {
		return out, fmt.Errorf("只能从当前项目的独立 AI 定时任务发布共享版本")
	}
	autoSeen := map[string]bool{}
	alreadySeen := map[string]bool{}
	blockerSeen := map[string]bool{}
	var auto []domain.SharedSchedulePublishAsset
	var already []domain.SharedSchedulePublishAsset
	canPublish := true
	block := func(typ, id, name, message string) {
		canPublish = false
		key := typ + "\x00" + id + "\x00" + message
		if blockerSeen[key] {
			return
		}
		blockerSeen[key] = true
		out.Blockers = append(out.Blockers, domain.SharedSchedulePublishBlocker{Type: typ, ID: id, Name: name, Message: message})
	}
	inAuto := func(typ, id string) bool { return autoSeen[typ+"\x00"+id] }
	via := func(owner string) string {
		if owner == "" {
			return "直接引用"
		}
		return "来自「" + owner + "」"
	}
	collectAgentDependencies := func(agent domain.AgentDefinition, published bool, owner string) {
		if strings.TrimSpace(agent.ProjectID) == "" {
			return
		}
		for _, ruleID := range agent.Rules {
			item, exists := r.Rule(ruleID)
			if !exists || item.Shared || (item.ProjectID != "" && item.ProjectID != agent.ProjectID) {
				continue
			}
			if published {
				if !inAuto("rule", item.ID) {
					key := "rule\x00" + item.ID
					autoSeen[key] = true
					auto = append(auto, domain.SharedSchedulePublishAsset{Type: "rule", ID: item.ID, Name: publishAssetName(item.Name, item.ID), Via: via(owner)})
				}
			} else {
				block("rule", item.ID, item.Name, fmt.Sprintf("规则「%s」不属于当前项目且尚未共享", publishAssetName(item.Name, item.ID)))
			}
		}
		for _, skillID := range agent.Skills {
			item, exists := r.Skill(skillID)
			if !exists || item.Shared || (item.ProjectID != "" && item.ProjectID != agent.ProjectID) {
				continue
			}
			if published {
				if !inAuto("skill", item.ID) {
					key := "skill\x00" + item.ID
					autoSeen[key] = true
					auto = append(auto, domain.SharedSchedulePublishAsset{Type: "skill", ID: item.ID, Name: publishAssetName(item.Name, item.ID), Via: via(owner)})
				}
			} else {
				block("skill", item.ID, item.Name, fmt.Sprintf("技能「%s」不属于当前项目且尚未共享", publishAssetName(item.Name, item.ID)))
			}
		}
	}
	collectAgent := func(agent domain.AgentDefinition, owner string) {
		if agent.Shared {
			if !alreadySeen["agent\x00"+agent.ID] && !inAuto("agent", agent.ID) {
				alreadySeen["agent\x00"+agent.ID] = true
				already = append(already, domain.SharedSchedulePublishAsset{Type: "agent", ID: agent.ID, Name: publishAssetName(agent.Name, agent.ID)})
			}
			// A shared role still carries its own private dependencies into
			// the shared catalog: resolving another project's shared role lets
			// a later edit publish its private rules and skills to everyone.
			collectAgentDependencies(agent, true, "")
			return
		}
		if !inAuto("agent", agent.ID) {
			autoSeen["agent\x00"+agent.ID] = true
			auto = append(auto, domain.SharedSchedulePublishAsset{Type: "agent", ID: agent.ID, Name: publishAssetName(agent.Name, agent.ID), Via: via(owner)})
		}
		collectAgentDependencies(agent, true, "角色「"+publishAssetName(agent.Name, agent.ID)+"」")
	}
	collectWorkflow := func(wf domain.WorkflowDefinition, owner string) {
		label := publishAssetName(wf.Name, wf.ID)
		if wf.Shared && wf.ProjectID != projectID && !wf.Generic {
			// Reusing another project's shared LOOP does not change its assets.
			if !alreadySeen["sop\x00"+wf.ID] && !inAuto("sop", wf.ID) {
				alreadySeen["sop\x00"+wf.ID] = true
				already = append(already, domain.SharedSchedulePublishAsset{Type: "sop", ID: wf.ID, Name: label})
			}
			// Its roles still have to resolve: saving the shared LOOP shares
			// its own private roles, which the reuse below never re-checks.
			if wfOwner := strings.TrimSpace(wf.ProjectID); wfOwner != "" {
				agentSeen := map[string]bool{}
				for _, node := range wf.Nodes {
					if node.Type != "agent" {
						continue
					}
					agentID := strings.TrimSpace(node.AgentID)
					if agentID == "" || domain.IsPreviewBuildAgent(agentID) || agentSeen[agentID] {
						continue
					}
					agentSeen[agentID] = true
					agent, exists := r.Agent(agentID)
					if !exists {
						block("agent", agentID, "", fmt.Sprintf("LOOP「%s」引用的角色「%s」不存在", label, agentID))
						continue
					}
					if ownerOfAgent := strings.TrimSpace(agent.ProjectID); ownerOfAgent == "" || (ownerOfAgent != wfOwner && !agent.Shared) {
						block("agent", agent.ID, agent.Name, fmt.Sprintf("LOOP「%s」引用的角色「%s」不属于当前项目且尚未共享", label, publishAssetName(agent.Name, agent.ID)))
					}
				}
			}
			return
		}
		if wf.Shared || wf.Generic {
			if !alreadySeen["sop\x00"+wf.ID] && !inAuto("sop", wf.ID) {
				alreadySeen["sop\x00"+wf.ID] = true
				already = append(already, domain.SharedSchedulePublishAsset{Type: "sop", ID: wf.ID, Name: label})
			}
		} else if !inAuto("sop", wf.ID) {
			candidate := wf
			candidate.Shared = true
			if err := r.ValidateWorkflowSharing(candidate); err != nil {
				message := fmt.Sprintf("LOOP「%s」无法共享：%s", label, err.Error())
				blockerType, blockerID, blockerName := "sandbox", wf.SandboxProfileID, ""
				if !wf.AutoSelectSandbox && strings.TrimSpace(wf.SandboxProfileID) != "" {
					if profile, exists := r.Sandbox(wf.SandboxProfileID); exists {
						blockerName = profile.Name
						if !profile.Shared {
							message = fmt.Sprintf("LOOP「%s」绑定的沙箱「%s」尚未共享（共享 LOOP 只能使用已共享的沙箱，请先共享该沙箱或开启自动选择沙箱）", label, profile.Name)
						}
					}
				}
				block(blockerType, blockerID, blockerName, message)
			}
			autoSeen["sop\x00"+wf.ID] = true
			auto = append(auto, domain.SharedSchedulePublishAsset{Type: "sop", ID: wf.ID, Name: label, Via: via(owner)})
		}
		if wf.Generic {
			return
		}
		wfOwner := strings.TrimSpace(wf.ProjectID)
		if wfOwner == "" {
			return
		}
		agentSeen := map[string]bool{}
		for _, node := range wf.Nodes {
			if node.Type != "agent" {
				continue
			}
			agentID := strings.TrimSpace(node.AgentID)
			if agentID == "" || domain.IsPreviewBuildAgent(agentID) || agentSeen[agentID] {
				continue
			}
			agentSeen[agentID] = true
			agent, exists := r.Agent(agentID)
			if !exists {
				block("agent", agentID, "", fmt.Sprintf("LOOP「%s」引用的角色「%s」不存在", label, agentID))
				continue
			}
			if ownerOfAgent := strings.TrimSpace(agent.ProjectID); ownerOfAgent == "" || (ownerOfAgent != wfOwner && !agent.Shared) {
				block("agent", agent.ID, agent.Name, fmt.Sprintf("LOOP「%s」引用的角色「%s」不属于当前项目且尚未共享", label, publishAssetName(agent.Name, agent.ID)))
				continue
			}
			collectAgent(agent, "LOOP「"+label+"」")
		}
	}

	// dependencies is what saving the referenced roles and LOOPs shares on its
	// own (their rules, skills and roles), read from the same records. The
	// publish pins those too; one that is not listed here was added between
	// the preview and the publish. Root assets are checked instead by the
	// publish's own reference walk.
	dependencies := r.savedScheduleDependencies(job.References, projectID)
	var assets []domain.SharedScheduleAsset
	assets, err := r.previewDirectScheduleReferences(job.References, projectID, block, func(canonical domain.AssistantReference, shared bool) {
		name := publishAssetName(canonical.Name, canonical.ID)
		switch {
		case shared && canonical.Type == "agent":
			// A shared role is reused as is, but saving it shares its private
			// rules and skills, so its dependencies still belong to this publish.
			if agent, ok := r.Agent(canonical.ID); ok {
				collectAgent(agent, "")
			}
		case shared:
			if !alreadySeen[canonical.Type+"\x00"+canonical.ID] && !inAuto(canonical.Type, canonical.ID) {
				alreadySeen[canonical.Type+"\x00"+canonical.ID] = true
				already = append(already, domain.SharedSchedulePublishAsset{Type: canonical.Type, ID: canonical.ID, Name: name})
			}
		case canonical.Type == "agent":
			if agent, ok := r.Agent(canonical.ID); ok {
				collectAgent(agent, "")
			}
		case canonical.Type == "skill":
			if !inAuto("skill", canonical.ID) {
				autoSeen["skill\x00"+canonical.ID] = true
				auto = append(auto, domain.SharedSchedulePublishAsset{Type: "skill", ID: canonical.ID, Name: name, Via: "直接引用"})
			}
		case canonical.Type == "sop":
			if wf, ok := r.Workflow(canonical.ID); ok {
				collectWorkflow(wf, "")
			}
		}
	})
	if err != nil {
		block("", "", "", err.Error())
	}
	out.AutoShared, out.AlreadyShared = auto, already
	out.CanPublish = canPublish
	out.PinnedAssets = []domain.SharedScheduleAsset{}
	if len(out.Blockers) == 0 {
		out.PinnedAssets = append(assets, dependencies...)
	}
	if len(out.Blockers) > 0 {
		// The publish path reports the first blocker as its ErrSharedScheduleReferences
		// error, so the message in the dialog and the one from a publish match.
		return out, fmt.Errorf("%w：%s", ErrSharedScheduleReferences, out.Blockers[0].Message)
	}
	return out, nil
}

// previewDirectScheduleReferences walks the job's direct references with the
// same rules as directScheduleReferences and calls visit for each resolved
// reference. Blockers are reported through block instead of an error so the
// preview can list every problem at once.
func (r *CatalogRepo) previewDirectScheduleReferences(refs []domain.AssistantReference, projectID string, block func(typ, id, name, message string), visit func(domain.AssistantReference, bool)) ([]domain.SharedScheduleAsset, error) {
	if len(refs) > 12 {
		block("", "", "", ErrSharedScheduleReferences.Error()+"：最多引用 12 个资产")
	}
	// assets is the manifest PublishSharedSchedule pins for the version; the
	// publish path compares what it resolves against it, so a dependency that
	// appears or disappears after this preview blocks the publish.
	assets := make([]domain.SharedScheduleAsset, 0, len(refs))
	seen := map[string]bool{}
	for _, raw := range refs {
		ref := domain.AssistantReference{Type: strings.TrimSpace(raw.Type), ID: strings.TrimSpace(raw.ID)}
		if seen[ref.Type+"\x00"+ref.ID] {
			continue
		}
		seen[ref.Type+"\x00"+ref.ID] = true
		if ref.Type != "agent" && ref.Type != "skill" && ref.Type != "sop" {
			block(ref.Type, ref.ID, "", fmt.Sprintf("%s 不支持随 AI 定时任务共享（仅支持角色、技能、LOOP）", ref.Type))
			continue
		}
		canonical, shared, found := r.sharedScheduleReference(ref)
		if ref.ID == "" || !found {
			block(ref.Type, ref.ID, "", fmt.Sprintf("%s/%s 不存在", ref.Type, ref.ID))
			continue
		}
		if !shared && canonical.ProjectID != projectID {
			block(ref.Type, canonical.ID, canonical.Name, fmt.Sprintf("%s「%s」不属于当前项目且尚未共享", ref.Type, publishAssetName(canonical.Name, canonical.ID)))
			continue
		}
		visit(canonical, shared)
		assets = append(assets, domain.SharedScheduleAsset{Type: canonical.Type, ID: canonical.ID, ProjectID: canonical.ProjectID})
	}
	return assets, nil
}

// storedScheduleAssets keeps only what a manifest pins: which assets, and the
// project each belongs to. Names travel with the request but are not identity.
func storedScheduleAssets(assets []domain.SharedScheduleAsset) []domain.SharedScheduleAsset {
	out := make([]domain.SharedScheduleAsset, 0, len(assets))
	for _, asset := range assets {
		out = append(out, domain.SharedScheduleAsset{Type: asset.Type, ID: asset.ID, ProjectID: asset.ProjectID})
	}
	return out
}

// savedScheduleDependencies lists the assets that saving the referenced roles
// and LOOPs shares as a side effect (a role's rules and skills, a LOOP's roles),
// resolved from stored records with the catalog save path's policy.
func (r *CatalogRepo) savedScheduleDependencies(refs []domain.AssistantReference, projectID string) []domain.SharedScheduleAsset {
	out := []domain.SharedScheduleAsset{}
	seen := map[string]bool{}
	add := func(typ, id, projectID string) {
		key := typ + "\x00" + id
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, domain.SharedScheduleAsset{Type: typ, ID: id, ProjectID: projectID})
	}
	agentDeps := func(agent domain.AgentDefinition) {
		if strings.TrimSpace(agent.ProjectID) == "" {
			return
		}
		for _, ruleID := range agent.Rules {
			if item, ok := r.Rule(ruleID); ok && item.ProjectID == agent.ProjectID {
				add("rule", item.ID, item.ProjectID)
			}
		}
		for _, skillID := range agent.Skills {
			if item, ok := r.Skill(skillID); ok && item.ProjectID == agent.ProjectID {
				add("skill", item.ID, item.ProjectID)
			}
		}
	}
	seenRef := map[string]bool{}
	for _, raw := range refs {
		key := raw.Type + "\x00" + raw.ID
		if seenRef[key] {
			continue
		}
		seenRef[key] = true
		canonical, shared, found := r.sharedScheduleReference(raw)
		if !found {
			continue
		}
		switch canonical.Type {
		case "agent":
			if agent, ok := r.Agent(canonical.ID); ok && (!shared || agent.ProjectID == projectID) {
				agentDeps(agent)
			}
		case "sop":
			wf, ok := r.Workflow(canonical.ID)
			if !ok || wf.Generic || (shared && wf.ProjectID != projectID) {
				continue
			}
			for _, node := range wf.Nodes {
				if node.Type != "agent" || domain.IsPreviewBuildAgent(node.AgentID) {
					continue
				}
				if agent, ok := r.Agent(node.AgentID); ok && agent.ProjectID == wf.ProjectID {
					add("agent", agent.ID, agent.ProjectID)
					agentDeps(agent)
				}
			}
		}
	}
	return out
}

func publishAssetName(name, id string) string {
	if strings.TrimSpace(name) == "" {
		return id
	}
	return name
}
