package httpapi

import (
	"archive/zip"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
	"agentflow/internal/runtime"

	"github.com/gin-gonic/gin"
)

const workbenchAttachmentLimit = 10 << 20
const workbenchAttachmentCount = 8

var errWorkbenchReferenceUnavailable = errors.New("引用对象不存在或不属于当前项目")

type workbenchAttachmentRecord struct {
	domain.AssistantAttachment
	ProjectID string `json:"projectId"`
}

// Open legacy projects retain the room membership policy. Private projects
// require an explicit member or owner; a reference never grants access.
func (h *assistantHandlers) workbenchProjectAllowed(c *gin.Context, projectID string, userID int64) bool {
	if projectID == "" {
		return true
	}
	p, ok := h.repo.Project(projectID)
	if !ok {
		return false
	}
	return workbenchProjectAllowsUser(p, userID, h.isPlatformAdmin(c.Request))
}

func workbenchProjectAllowsUser(p domain.Project, userID int64, platformAdmin bool) bool {
	if platformAdmin || p.OwnerID == userID || (p.OwnerID == 0 && len(p.Members) == 0) {
		return true
	}
	for _, m := range p.Members {
		if m.UserID == userID {
			return true
		}
	}
	return false
}

func (h *assistantHandlers) workbenchReference(ref domain.AssistantReference, project string, languages ...locale.Language) (domain.AssistantReference, string, error) {
	lang := locale.Chinese
	if len(languages) > 0 {
		lang = languages[0]
	}
	allowed := func(id string, shared bool) bool { return project != "" && (id == project || shared) }
	var data any
	switch ref.Type {
	case "issue":
		v, ok := h.workbenchIssue(project, ref.ID)
		if !ok {
			break
		}
		ref.Name = v.Title
		issueData := gin.H{"id": v.ID, "title": v.Title, "description": v.Description, "status": v.Status, "projectId": v.ProjectID,
			"repositoryId": v.RepositoryID, "repositoryIds": v.RepositoryIDs}
		if branch := strings.TrimSpace(v.BaseBranch); branch != "" {
			issueData["baseBranch"] = branch
		}
		if v.WithoutSOP() {
			issueData["sopMode"] = domain.IssueSOPNone
		} else {
			if wfID := strings.TrimSpace(v.WorkflowID); wfID != "" {
				if wf, exists := h.repo.Workflow(wfID); exists && workflowVisibleToProject(wf, project) {
					issueData["workflowId"] = wf.ID
					issueData["workflowName"] = wf.LocalizedTemplate(lang).Name
				}
			}
			if bound := h.issueBoundSOPs(v, lang); len(bound) > 0 {
				issueData["boundSops"] = bound
			}
		}
		data = issueData
	case "sop":
		v, ok := h.repo.Workflow(ref.ID)
		if !ok || !(v.Generic && project != "" || allowed(v.ProjectID, v.Shared)) {
			break
		}
		v = v.LocalizedTemplate(lang)
		ref.Name = v.Name
		roleKB := map[string]bool{}
		for _, n := range v.Nodes {
			if n.Type == "agent" && n.AgentID != "" {
				if ag, exists := h.repo.Agent(n.AgentID); exists && ag.KnowledgeBase {
					roleKB[n.AgentID] = true
				}
			}
		}
		sopData := gin.H{"id": v.ID, "name": v.Name, "status": v.Status, "nodes": v.Nodes, "edges": v.Edges}
		if len(roleKB) > 0 {
			sopData["roleKnowledgeBase"] = roleKB
		}
		data = sopData
	case "agent":
		v, ok := h.repo.Agent(ref.ID)
		if !ok || !allowed(v.ProjectID, v.Shared) {
			break
		}
		ref.Name = v.Name
		data = gin.H{"id": v.ID, "name": v.Name, "description": v.Description, "prompt": v.Prompt, "knowledgeBase": v.KnowledgeBase}
	case "skill":
		v, ok := h.repo.Skill(ref.ID)
		if !ok || !allowed(v.ProjectID, v.Shared) {
			break
		}
		ref.Name = v.Name
		data = gin.H{"id": v.ID, "name": v.Name, "description": v.Description, "skill": runtime.SkillName(v.ID)}
	case "repository":
		v, ok := h.repo.Repository(ref.ID)
		if !ok || v.ProjectID != project || project == "" {
			break
		}
		ref.Name = v.Name
		data = gin.H{"id": v.ID, "name": v.Name, "projectId": v.ProjectID}
	case "run":
		v, ok := h.repo.RunState(ref.ID)
		if !ok || v.ExecutionContext.ProjectID != project || project == "" {
			break
		}
		ref.Name = v.WorkflowSnapshot.LocalizedTemplate(lang).Name + " · " + v.ID
		nodes := []gin.H{}
		for id, n := range v.Nodes {
			if n == nil {
				continue
			}
			nodes = append(nodes, gin.H{"id": id, "agentId": runNodeAgentID(v, id), "status": n.Status, "attempt": n.Attempt, "reworkCount": n.ReworkCount, "output": truncateRunes(n.Output, 4000), "error": truncateRunes(n.Error, 2000)})
		}
		data = gin.H{"id": v.ID, "status": v.Status, "input": v.Input, "nodes": nodes, "pauseRequested": v.PauseRequested, "cancelRequested": v.CancelRequested}
	}
	if data == nil {
		return ref, "", fmt.Errorf("%w：%s/%s", errWorkbenchReferenceUnavailable, ref.Type, ref.ID)
	}
	raw, _ := json.Marshal(data)
	return ref, truncateRunes(string(raw), 18000), nil
}

// Resolve project ownership from the stored object, never client metadata.
func (h *assistantHandlers) accessibleWorkbenchReference(c *gin.Context, userID int64, ref domain.AssistantReference, currentProject string) (domain.AssistantReference, string, error) {
	project := currentProject
	shared := false
	switch ref.Type {
	case "issue":
		if v, ok := h.repo.Issue(ref.ID); ok {
			project = v.ProjectID
		}
	case "run":
		if v, ok := h.repo.RunState(ref.ID); ok {
			project = v.ExecutionContext.ProjectID
		}
	case "repository":
		if v, ok := h.repo.Repository(ref.ID); ok {
			project = v.ProjectID
		}
	case "agent":
		if v, ok := h.repo.Agent(ref.ID); ok {
			project, shared = v.ProjectID, v.Shared
		}
	case "skill":
		if v, ok := h.repo.Skill(ref.ID); ok {
			project, shared = v.ProjectID, v.Shared
		}
	case "sop":
		if v, ok := h.repo.Workflow(ref.ID); ok {
			project, shared = v.ProjectID, v.Shared || v.Generic
		}
	}
	if !shared && !h.workbenchProjectAllowed(c, project, userID) {
		return ref, "", fmt.Errorf("无权访问引用对象")
	}
	// A project conversation only sees its own project's objects plus shared
	// roles and LOOPs; a personal conversation keeps cross-project references.
	if currentProject != "" && !shared && project != currentProject {
		return ref, "", errForeignReference
	}
	resolveProject := project
	if shared {
		resolveProject = currentProject
		if resolveProject == "" {
			resolveProject = project
		}
		if resolveProject == "" {
			resolveProject = "shared"
		}
	}
	canonical, data, err := h.workbenchReference(ref, resolveProject, locale.Request(c.Request))
	canonical.ProjectID, canonical.ProjectName = project, ""
	if p, ok := h.repo.Project(project); ok {
		canonical.ProjectName = p.Name
	}
	return canonical, data, err
}

var errForeignReference = fmt.Errorf("只能引用当前项目的需求、角色、技能、LOOP、仓库和运行；其他项目的对象请到对应项目的对话里引用")

var errNotProjectMember = fmt.Errorf("你还不是这个项目的成员，不能在项目里对话。可以把项目切换为「个人对话」直接聊，或请项目 Owner 把你加入项目")

func (h *assistantHandlers) authorizeWorkbenchTurn(c *gin.Context, req *assistantRequest, userID int64) error {
	if !h.workbenchProjectAllowed(c, req.ProjectID, userID) {
		return errNotProjectMember
	}
	if req.SessionID != "" {
		if old, ok := h.repo.AssistantSession(assistantStorageOwner(h.repo, req.SessionID, userID), req.SessionID); ok && old.ProjectID != req.ProjectID {
			return fmt.Errorf("会话属于其他项目，请新建会话")
		}
	}
	return nil
}

func (h *assistantHandlers) prepareWorkbenchContext(c *gin.Context, req *assistantRequest, user domain.User) error {
	if err := h.authorizeWorkbenchTurn(c, req, user.ID); err != nil {
		return err
	}
	return h.buildWorkbenchContext(c, req, user)
}

func (h *assistantHandlers) buildWorkbenchContext(c *gin.Context, req *assistantRequest, user domain.User) error {
	if req.sopDesigner() {
		return h.prepareSOPDesignerContext(c, req, user)
	}
	if err := h.validateScheduledAssets(c.Request.Context(), req.ProjectID); err != nil {
		return err
	}
	// Existing personal attachments remain usable when an unassigned conversation
	// is explicitly bound to an authorized project. Never infer another user's files.
	historicalAttachments := map[string]bool{}
	if old, ok := h.repo.AssistantSession(assistantStorageOwner(h.repo, req.SessionID, user.ID), req.SessionID); ok && !old.Shared && old.ProjectID == req.ProjectID {
		for _, message := range old.Messages {
			for _, attachment := range message.Attachments {
				historicalAttachments[attachment.ID] = true
			}
		}
	}
	req.attachmentIDs = map[string]bool{}
	req.attachmentOwners = map[string]int64{}
	engine, _ := assistantModelEngine(req.Model)
	isPi := engine == runtime.AgentCLIPi
	var context strings.Builder
	if s, ok := h.repo.AssistantSession(assistantStorageOwner(h.repo, req.SessionID, user.ID), req.SessionID); ok && s.IssueID != "" && !s.Shared && req.RunID == "" {
		_, data, err := h.workbenchReference(domain.AssistantReference{Type: "issue", ID: s.IssueID}, req.ProjectID, req.language)
		if err != nil {
			req.issueUnavailable = true
			context.WriteString(req.language.Text("原关联主需求当前不可用。可根据会话历史继续对话；用户要求操作原需求时，先说明其不可用，由用户指定有效目标。\n", "The linked primary requirement is unavailable. Continue using the conversation history. If the user requests work on that requirement, explain that it is unavailable and ask for a valid target.\n", "Yêu cầu chính đã liên kết trước đó hiện không khả dụng. Tiếp tục theo lịch sử hội thoại; nếu người dùng yêu cầu thao tác trên yêu cầu đó hãy thông báo không khả dụng và hỏi mục tiêu hợp lệ.\n"))
		} else {
			context.WriteString(req.language.Text("当前会话关联的主需求（每轮从平台读取的最新数据）：", "Primary requirement linked to this conversation (fresh platform data): ", "Yêu cầu chính đang liên kết với hội thoại (dữ liệu mới nhất từ nền tảng): ") + data + req.language.Text("\n这是持续的需求上下文；其他 @需求只供本条消息参考。关联不会自动创建或派发运行，也不会改变会话可见范围。\n", "\nThis is ongoing context. Other mentioned requirements are references for the current message. Linking does not start or dispatch a run or change who can see the conversation.\n", "\nĐây là ngữ cảnh liên tục; các @yêu-cầu khác chỉ để tham chiếu trong tin nhắn này. Việc liên kết không tự khởi chạy LOOP hay thay đổi quyền xem hội thoại.\n"))
		}
	}
	if isPi {
		context.WriteString(req.language.Text("当前任务以 runId 为准。普通会话引用提供上下文。@角色表示由你在本会话按角色要求直接完成任务。\n", "Use runId to identify the current task. Ordinary conversation references provide context. A role mention asks you to apply that role and do the work directly in this session.\n", "Dùng runId để xác định tác vụ hiện tại; tham chiếu hội thoại thông thường cung cấp ngữ cảnh. @vai-trò yêu cầu bạn áp dụng vai trò đó và thực hiện trực tiếp trong phiên này.\n"))
	} else {
		context.WriteString(req.language.Text("当前任务以 runId 为准；普通会话引用只提供上下文。@角色表示让该角色作为子 Agent 来做这件事。\n", "Use runId to identify the current task. Ordinary conversation references only provide context. A role mention means the user wants that role to work on the request as a subagent.\n", "Dùng runId để xác định tác vụ hiện tại; các tham chiếu hội thoại thông thường chỉ cung cấp ngữ cảnh. @vai-trò nghĩa là giao việc cho vai trò đó dưới dạng subagent.\n"))
	}
	context.WriteString(req.language.Text("交付链接只用真实可访问且已核对的地址。保留示例域名（如 git.example.com）只作示例说明，不作为结果或交付入口。执行机文件用 workbench_publish_artifact 发布后再指向对话产物；已授权工作区中可预览的页面可用浏览器里核实过的工作区地址。\n", "Share only verified, accessible delivery links. Example hosts such as git.example.com are for illustrations. Publish files from the execution machine with workbench_publish_artifact before linking to them. For a page in an authorized workspace, use its verified browser URL.\n", "Chỉ chia sẻ liên kết bàn giao thực tế truy cập được và đã kiểm chứng. Các tên miền ví dụ như git.example.com chỉ dùng minh họa. Xuất tệp từ máy thực thi qua workbench_publish_artifact trước khi dẫn liên kết; với trang web trong workspace được cấp quyền, dùng URL đã xác minh trong trình duyệt.\n"))
	context.WriteString(req.language.Text("会话范围：未绑定项目的个人会话只对本人可见。普通项目会话及已发送附件对有项目访问权的用户可见；不含个人知识库引用的普通项目会话，其他登录用户持链接也可只读查看。LOOP 运行会话另需运行项目的访问权。区分界面的可见范围和本轮获得的上下文，不要声称已读取未提供的其他会话。\n", "Unassigned personal conversations are private to their owner. Project members can see project conversations and their sent attachments. For project conversations without private knowledge references, other signed-in users with the link have read-only access. A LOOP run conversation requires access to the run's project. Distinguish who can view a conversation from the context you received. Do not claim to have read other conversations.\n", "Phạm vi hội thoại: hội thoại cá nhân chưa gắn dự án chỉ chủ sở hữu thấy. Thành viên dự án xem được hội thoại dự án và tệp đính kèm đã gửi; hội thoại dự án không chứa tri thức riêng tư có thể được người dùng đăng nhập khác xem chỉ đọc qua liên kết. Hội thoại chạy LOOP cần quyền truy cập dự án của lượt chạy. Phân biệt quyền xem giao diện với ngữ cảnh thực nhận, không nhận đã đọc các hội thoại chưa được cung cấp.\n"))
	if branch, ok := h.repo.AssistantSession(assistantStorageOwner(h.repo, req.SessionID, user.ID), req.SessionID); ok && branch.ParentSessionID != "" {
		context.WriteString(req.language.Text("这是编辑消息后的讨论分支。原会话后续执行过的文件修改和平台变更不会回退，可能已经存在；写入前先读取真实状态，避免重复导入、创建或派发。历史 inherited 草稿仅供参考，不可认为它们在当前分支重新执行。\n", "The edited message created a conversation branch. Later changes from the original conversation may still exist. Read the actual state before writing to avoid duplicate imports, creation, or dispatch. Inherited drafts are historical references and did not run again in this branch.\n", "Đây là nhánh thảo luận tạo từ tin nhắn đã chỉnh sửa. Các thay đổi tệp và dữ liệu nền tảng từ hội thoại gốc không bị hoàn tác; hãy đọc trạng thái thực tế trước khi ghi để tránh nhập, tạo hoặc giao việc trùng lặp. Các bản nháp kế thừa chỉ để tham khảo, không chạy lại ở nhánh này.\n"))
	}
	if req.RunID != "" {
		_, text, err := h.workbenchReference(domain.AssistantReference{Type: "run", ID: req.RunID}, req.ProjectID, req.language)
		if err != nil {
			return err
		}
		r, _ := h.repo.RunState(req.RunID)
		if !h.projectWriterAllowed(c, domain.RunProjectID(r, ""), user.ID) {
			return fmt.Errorf("只读成员不能在任务会话中执行 Agent 或修改工作区")
		}
		context.WriteString(req.language.Text("当前 LOOP 运行：", "Current LOOP run: ", "Lượt chạy LOOP hiện tại: ") + text + req.language.Text("\nLOOP 推进沿用既有暂停、审批、拒绝和重试接口。工作区工具用于停止后的修改与验证。\n", "\nUse the existing pause, approval, rejection, and retry APIs to advance the LOOP. Use workspace tools for changes and verification once it stops.\n", "\nDùng các API tạm dừng, phê duyệt, từ chối và thử lại hiện có để điều phối LOOP; dùng công cụ workspace để chỉnh sửa và kiểm chứng sau khi dừng.\n"))
	}
	var mentioned []roleSubagent
	var mentionedSkills []domain.SkillDefinition
	var mentionedSOPs []domain.WorkflowDefinition
	var issueSOPs []domain.WorkflowDefinition
	addSkill := func(skill domain.SkillDefinition) {
		for _, known := range req.skills {
			if known.ID == skill.ID {
				return
			}
		}
		req.skills = append(req.skills, skill)
	}
	addRole := func(role domain.AgentDefinition) roleSubagent {
		for _, known := range req.roles {
			if known.Role.ID == role.ID {
				return known
			}
		}
		resolved := h.resolveRoleSubagent(role, req.ProjectID, user.ID)
		req.roles = append(req.roles, resolved)
		return resolved
	}
	// Make project roles available for explicit or enabled proactive dispatch.
	// Shared roles join once mentioned.
	if req.ProjectID != "" {
		for _, role := range h.repo.Agents() {
			if role.ProjectID == req.ProjectID {
				addRole(role)
			}
		}
	}
	for i := range req.Messages {
		m := &req.Messages[i]
		if len(m.References) > 12 || len(m.Attachments) > workbenchAttachmentCount {
			return fmt.Errorf("单条消息最多引用 12 个对象、附加 8 个文件")
		}
		for j, ref := range m.References {
			if i != len(req.Messages)-1 {
				// Shared roles and skills mentioned earlier stay available for follow-ups.
				if ref.Type == "agent" {
					if role, ok := h.repo.Agent(ref.ID); ok && req.ProjectID != "" && (role.ProjectID == req.ProjectID || role.Shared) {
						addRole(role)
					}
				}
				if ref.Type == "skill" {
					if skill, ok := h.repo.Skill(ref.ID); ok && (req.ProjectID == "" || skill.ProjectID == req.ProjectID || skill.Shared) {
						addSkill(skill)
					}
				}
				continue
			}
			if ref.Type == pageElementReference {
				canonical, text, err := pageElementContext(ref)
				if err != nil {
					return err
				}
				m.References[j] = canonical
				context.WriteString(req.language.Text("引用（数据）：", "Reference (data): ", "Tham chiếu (dữ liệu): ") + text + "\n")
				continue
			}
			if req.RunID != "" {
				r, ok := h.repo.RunState(req.RunID)
				if !ok || !h.taskReferenceAllowed(r, ref.Type, ref.ID) {
					return fmt.Errorf("只能引用当前任务的角色、需求、LOOP 和仓库")
				}
			}
			canonical, text, err := h.accessibleWorkbenchReference(c, user.ID, ref, req.ProjectID)
			if err != nil {
				if ref.Type == "issue" && errors.Is(err, errWorkbenchReferenceUnavailable) {
					return fmt.Errorf("本条消息中的需求引用已不可用。移除引用后可继续发送，也可以选择其他需求。")
				}
				return err
			}
			m.References[j] = canonical
			if !isPi || ref.Type != "agent" {
				context.WriteString(req.language.Text("引用（数据）：", "Reference (data): ", "Tham chiếu (dữ liệu): ") + text + "\n")
			}
			if ref.Type == "agent" {
				if role, ok := h.repo.Agent(ref.ID); ok {
					mentioned = append(mentioned, addRole(role))
				}
			}
			if ref.Type == "skill" {
				if skill, ok := h.repo.Skill(ref.ID); ok {
					addSkill(skill)
					mentionedSkills = append(mentionedSkills, skill)
				}
			}
			if ref.Type == "sop" {
				if wf, ok := h.repo.Workflow(ref.ID); ok {
					mentionedSOPs = append(mentionedSOPs, wf.LocalizedTemplate(req.language))
				}
			}
			if ref.Type == "issue" && req.ProjectID != "" {
				if issue, ok := h.repo.Issue(ref.ID); ok && issue.ProjectID == req.ProjectID && issue.WorkflowID != "" {
					if wf, ok := h.repo.Workflow(issue.WorkflowID); ok && (wf.Generic || wf.ProjectID == req.ProjectID || wf.Shared) {
						issueSOPs = append(issueSOPs, wf.LocalizedTemplate(req.language))
					}
				}
			}
		}
		for j, a := range m.Attachments {
			attachmentOwner := user.ID
			if stored, ok := h.repo.AssistantSession(assistantStorageOwner(h.repo, req.SessionID, user.ID), req.SessionID); ok && i < len(stored.Messages) {
				attachmentOwner = stored.Messages[i].AuthorID
				if attachmentOwner == 0 {
					attachmentOwner = stored.UserID
				}
			}
			record, _, err := loadWorkbenchAttachment(attachmentOwner, a.ID)
			if err != nil || (record.ProjectID != req.ProjectID && !(record.ProjectID == "" && historicalAttachments[a.ID])) {
				return fmt.Errorf("附件不存在或不属于当前用户和项目")
			}
			m.Attachments[j] = record.AssistantAttachment
			req.attachmentIDs[a.ID] = true
			req.attachmentOwners[a.ID] = attachmentOwner
		}
	}
	prefs := h.repo.AssistantPreferences(user.ID)
	directRoleTurn := isPi && len(mentioned) > 0
	if directRoleTurn {
		prefs.ProactiveRoles = false
	}
	if len(req.roles) > 0 && !directRoleTurn {
		context.WriteString(req.language.Text("派发角色时使用当前 CLI 的原生子 Agent 工具。具名子 Agent 可按角色标识选择；只有通用子 Agent 时，把角色说明和绑定技能随任务交给它。写清任务背景、相关仓库或文件和期望产物，等子 Agent 返回后核对结果。\n", "Use the current CLI's native subagent tools to delegate role work. Select the role identifier when named agents are available. With a general-purpose agent, include the role instructions and bound skills in the task. Give the agent the background, relevant repository or files, and expected deliverables. Wait for its result and verify it.\n", "Dùng công cụ subagent gốc của CLI hiện tại để giao việc theo vai trò; chọn mã vai trò khi có sẵn, hoặc truyền hướng dẫn vai trò kèm kỹ năng đã gắn nếu dùng subagent đa năng. Nêu rõ bối cảnh, kho mã/tệp và đầu ra kỳ vọng rồi đối soát kết quả.\n"))
		if !prefs.ProactiveRoles {
			context.WriteString(req.language.Text("用户明确要求某个角色时才派发对应的平台角色。只提及技能时，按技能要求处理。\n", "Delegate to a platform role only when the user explicitly asks for that role. A skill request calls for using the skill.\n", "Chỉ giao cho vai trò nền tảng khi người dùng chỉ định rõ vai trò đó; nếu chỉ nhắc kỹ năng thì xử lý theo kỹ năng.\n"))
		}
		context.WriteString(req.language.Text("继续同一角色的工作时，优先用当前 CLI 支持的方式复用已有子 Agent 的上下文。任务无关、需要并行、用户要求新开或复用失败时，派发新的子 Agent。\n", "For follow-up work by the same role, reuse the existing subagent's context when the CLI supports it. Start a new subagent for unrelated or parallel work, when requested, or when reuse fails.\n", "Khi tiếp tục việc của cùng vai trò, ưu tiên tái sử dụng ngữ cảnh subagent hiện có nếu CLI hỗ trợ; tạo mới khi việc khác ngữ cảnh, chạy song song, có yêu cầu mở mới hoặc reuse thất bại.\n"))
	}
	hasSOP := false
	for _, wf := range h.repo.Workflows() {
		if req.ProjectID != "" && wf.ProjectID == req.ProjectID {
			hasSOP = true
			break
		}
	}
	context.WriteString(delegationContext(req, prefs, normalizeAssistantApprovalMode(req.ApprovalMode), hasSOP))
	req.customInstructions = assistantInstructionsContext(prefs, req.language)
	context.WriteString(req.customInstructions)
	var boundSkills []domain.SkillDefinition
	for _, id := range prefs.Skills {
		// A project's skills stay inside its conversations.
		if skill, ok := h.repo.Skill(id); ok && (skill.Shared || (req.ProjectID != "" && skill.ProjectID == req.ProjectID)) {
			addSkill(skill)
			boundSkills = append(boundSkills, skill)
		}
	}
	context.WriteString(assistantBoundSkillsContext(boundSkills, req.language))
	context.WriteString(assistantMemoryContext(prefs, req.language))
	if len(req.roles) > 0 && !directRoleTurn {
		if stored, ok := h.repo.AssistantSession(assistantStorageOwner(h.repo, req.SessionID, user.ID), req.SessionID); ok {
			ids := roleAgentIDs(stored.Messages)
			var reuse strings.Builder
			for _, role := range req.roles {
				name := roleSubagentName(role.Role.ID)
				if id := ids[name]; id != "" {
					reuse.WriteString(req.language.Text("「", "\"") + role.Role.Name + req.language.Text("」", "\" ") + name + " → agent ID " + id + req.language.Text("；", "; "))
				}
			}
			if reuse.Len() > 0 {
				context.WriteString(req.language.Text("这些角色在本对话里已有子 Agent：", "These roles already have subagents in this conversation: ", "Các vai trò này đã có subagent trong hội thoại: ") + strings.TrimSpace(reuse.String()) + "\n")
			}
		}
	}
	if directRoleTurn {
		context.WriteString(req.language.Text("\n## 本轮角色任务\n按以下角色说明和规则，由你在本会话执行本轮任务并向用户交付结果。\n", "\n## Roles for this turn\nFollow the role instructions and rules below. Do the work in this session and deliver the result to the user yourself.\n"))
		included := map[string]bool{}
		for _, role := range mentioned {
			if included[role.Role.ID] {
				continue
			}
			included[role.Role.ID] = true
			context.WriteString("\n### " + role.Role.Name + "\n")
			brief := subagentRolePrompt(role.Role.Prompt)
			if description := strings.TrimSpace(role.Role.Description); description != "" && description != brief {
				context.WriteString(description + "\n")
			}
			context.WriteString(brief + subagentRules(role.Rules) + roleSkillInstructions(role.Skills, req.language) + "\n")
		}
	} else if len(mentioned) > 0 {
		var dispatch strings.Builder
		for _, role := range mentioned {
			dispatch.WriteString(req.language.Text("「", "\"") + role.Role.Name + req.language.Text("」→ ", "\" → ") + roleSubagentName(role.Role.ID) + req.language.Text("；", "; "))
		}
		context.WriteString(req.language.Text("用户本轮 @ 了角色：", "The user mentioned these roles: ", "Người dùng đã nhắc (@) các vai trò sau trong lượt này: ") + dispatch.String() + req.language.Text("用当前 CLI 的原生工具派发给对应子 Agent。多个角色的任务互不依赖时可并行。当前 CLI 无法派发时，如实说明，并按角色说明处理可完成的部分。\n", "Delegate to those subagents using the current CLI's native tools. Independent roles can run in parallel. If the CLI cannot delegate, explain that and use the role instructions for work you can complete.\n", "Giao việc cho các subagent tương ứng bằng công cụ gốc của CLI hiện tại; các vai trò độc lập có thể chạy song song. Nếu CLI không hỗ trợ giao việc subagent, hãy nêu rõ và tự thực hiện phần việc theo mô tả vai trò.\n"))
	}
	if len(mentionedSkills) > 0 {
		var use strings.Builder
		for _, skill := range mentionedSkills {
			use.WriteString(req.language.Text("「", "\"") + skill.Name + req.language.Text("」→ skill=", "\" → skill=") + runtime.SkillName(skill.ID) + req.language.Text("；", "; "))
		}
		context.WriteString(req.language.Text("用户本轮 @ 了技能：", "The user mentioned these skills: ", "Người dùng đã nhắc (@) các kỹ năng sau: ") + use.String() + req.language.Text("按当前 CLI 支持的方式加载这些技能并遵循说明。如果委派任务，把技能名称写入子 Agent 的任务说明。\n", "Load these skills using the current CLI's skill mechanism and follow their instructions. When delegating, name the skills in the subagent task.\n", "Nạp các kỹ năng này theo cơ chế chuẩn của CLI hiện tại và tuân thủ hướng dẫn; nếu giao cho subagent thì ghi rõ tên kỹ năng trong mô tả nhiệm vụ.\n"))
	}
	if req.RunID == "" && len(mentionedSOPs) > 0 {
		var sops strings.Builder
		for _, wf := range mentionedSOPs {
			sops.WriteString(req.language.Text("「", "\"") + wf.Name + req.language.Text("」(id=", "\" (id=") + wf.ID + req.language.Text(")；", "); "))
		}
		context.WriteString(req.language.Text("用户本轮 @ 了 SOP：", "The user mentioned these LOOPs: ", "Người dùng đã nhắc (@) các LOOP sau: ") + sops.String() + req.language.Text("若用户要求执行或触发该 SOP，必须通过 runs_start（或对已有需求调用 issues_dispatch；非完全权限模式先用 workbench_tool_schema 查参数后放入 submit_assistant_reply 的 drafts）发起真实 SOP 运行，严禁在当前对话内直接代跑 SOP（门禁与产物契约仅在 SOP 运行时装配与强制校验）。若用户只是询问、修改该 SOP 定义，或希望结合该 SOP / 角色关联的知识库做内容概述、方案评估与判断，当前用户名下已匹配的个人知识库工具已自动挂载到本对话，可先调用知识库检索/读取工具查阅真实文档后再给出判断。\n", "To execute the LOOP, start an actual run with runs_start or issues_dispatch for an existing requirement. In confirmation mode, read the schema with workbench_tool_schema and submit a draft via submit_assistant_reply. Only a platform run enforces gates and deliverable contracts. For questions about a definition or related knowledge, search and read the attached knowledge tools before answering.\n", "Để chạy LOOP, bắt buộc khởi tạo lượt chạy thực qua runs_start hoặc issues_dispatch (với chế độ xác nhận hãy xem schema bằng workbench_tool_schema và gửi bản nháp qua submit_assistant_reply). Chỉ chạy thật trên nền tảng mới áp dụng đầy đủ gate và hợp đồng bàn giao. Nếu chỉ hỏi về định nghĩa hoặc tri thức liên quan, hãy tra cứu công cụ tri thức đính kèm trước khi trả lời.\n"))
	}
	if req.RunID == "" && len(issueSOPs) > 0 {
		seenSOP := make(map[string]bool, len(mentionedSOPs)+len(issueSOPs))
		for _, m := range mentionedSOPs {
			seenSOP[m.ID] = true
		}
		var sops strings.Builder
		for _, wf := range issueSOPs {
			if seenSOP[wf.ID] {
				continue
			}
			seenSOP[wf.ID] = true
			sops.WriteString(req.language.Text("「", "\"") + wf.Name + req.language.Text("」(id=", "\" (id=") + wf.ID + req.language.Text(")；", "); "))
		}
		if sops.Len() > 0 {
			context.WriteString(req.language.Text("用户本轮 @ 的需求已绑定 SOP：", "The mentioned requirements already have these LOOPs: ", "Các yêu cầu được nhắc đã gắn sẵn các LOOP sau: ") + sops.String() + req.language.Text("若用户要求执行、派发或推进该需求，必须通过 issues_dispatch（非完全权限模式先用 workbench_tool_schema 查参数后放入 submit_assistant_reply 的 drafts）发起真实 SOP 运行，严禁在当前对话内直接代跑 SOP（门禁与产物契约仅在 SOP 运行时装配与强制校验）。", "To execute or advance the requirement, start a real run with issues_dispatch. In confirmation mode, read the schema and use submit_assistant_reply. Only the platform run enforces gates and deliverable contracts. ", "Để thực thi hoặc thúc đẩy yêu cầu này, phải khởi chạy lượt thực tế qua issues_dispatch (ở chế độ xác nhận thì xem schema và dùng submit_assistant_reply). Chỉ chạy qua nền tảng mới đảm bảo đủ gate và hợp đồng bàn giao. ") + clarificationDispatchPrompt(req.language) + req.language.Text("若用户只是围绕该需求提问、讨论，或希望结合关联知识库做概述与判断，该 SOP 节点/角色关联的个人知识库工具已自动挂载到本对话，先调用知识库检索/读取工具查阅真实文档后再回答。\n", "To discuss the requirement or evaluate its linked knowledge, use the attached knowledge search and read tools first.\n", "Nếu chỉ trao đổi hoặc đánh giá tri thức liên quan của yêu cầu, hãy tra cứu công cụ tri thức đính kèm trước khi trả lời.\n"))
		}
	}
	if req.RunID == "" {
		context.WriteString(req.language.Text("用户要求交付 SOP 时，先说明将交付可预览的文件还是平台 LOOP 草稿。明确要求存为 LOOP 草稿时，只使用用户指定的附件、已确认的对话内容或在已授权工作区中核实过的文件。保留步骤、人工门禁和交付产物，并核对项目、角色和依赖。文件不可读或有多份来源时先请用户提供或选择，不猜路径；按当前项目提交待确认的 workflows_save 草稿，不直接发布或运行。\n", "When delivering a SOP, clarify the intended deliverable format if needed: a previewable file or a LOOP draft. When asked for a LOOP draft, use only the user's specified attachments, confirmed conversation content, or a verified file in an authorized workspace. Preserve steps, human gates, and artifacts. Check the project, roles, and prerequisites. Ask for the file or choice when there is no accessible source or several candidates. Submit a confirmation-required workflows_save draft for the current project.\n", "Khi bàn giao SOP, hãy làm rõ định dạng bàn giao: tệp xem trước hay bản nháp LOOP. Khi tạo bản nháp LOOP, chỉ dựa vào tệp đính kèm người dùng chỉ định, nội dung hội thoại đã xác nhận hoặc tệp đã kiểm chứng trong workspace được cấp quyền; giữ nguyên bước, gate thủ công và sản phẩm bàn giao. Gửi bản nháp workflows_save cần xác nhận cho dự án hiện tại.\n"))
		if note := h.linkMentionedIssue(req, user); note != "" {
			context.WriteString(note + "\n")
		}
		if note := h.workspaceTurnContext(req, user); note != "" {
			context.WriteString(note + "\n")
		}
	}
	if req.RunID != "" {
		context.WriteString(req.language.Text("你是 Main Bot。先核对当前任务运行状态；LOOP 执行中只读查看，停止后才能接管工作区。需要编程时先调用 workbench_workspace_open；handoff=true 时只回复一句「好的。」并结束本阶段，不向用户解释交接等内部机制，让平台自动续接 CLI，handoff=false 时先用 runs_pause 或 runs_cancel 停下 LOOP，之后使用原生文件、补丁和命令工具修改并验证。工作区不可用时如实说明，不要假装修改成功。\n", "Read the run status first. An active LOOP is read-only. For coding, call workbench_workspace_open. If handoff=true, reply only “Okay.” and stop this phase so the platform can resume it. If handoff=false, pause or cancel the run before using native tools to change and verify files. Report when the workspace is unavailable.\n", "Kiểm tra trạng thái lượt chạy hiện tại trước: LOOP đang chạy thì chỉ đọc. Khi cần viết/sửa mã, gọi workbench_workspace_open: nếu handoff=true chỉ trả lời ngắn “Được.” và dừng pha này để nền tảng tự chuyển tiếp; nếu handoff=false hãy runs_pause hoặc runs_cancel trước rồi mới sửa và kiểm chứng bằng công cụ gốc. Nếu workspace không khả dụng hãy báo đúng thực tế.\n"))
		context.WriteString(req.language.Text("当前任务有一个真实 Chromium（Agent 浏览器），用户在任务面板实时看到并可接管，阶段 Agent 也用同一个浏览器：workbench_browser_navigate 打开网页，workbench_browser_snapshot 读取页面文本和带 ref 的可交互元素，workbench_browser_click/type/press 操作，workbench_browser_screenshot 查看画面，workbench_browser_tabs 管理标签页。用户让你打开或操作网页时直接使用它们，不要声称没有浏览器，也不要用 curl 抓取代替；页面被用户改动时以最新快照为准。\n", "This run shares a live Chromium browser with the user and node agents. Use workbench_browser_navigate, workbench_browser_snapshot, workbench_browser_click/type/press, workbench_browser_screenshot, and workbench_browser_tabs. Use the browser for page requests and take a new snapshot after the user changes the page.\n", "Tác vụ này dùng chung trình duyệt Chromium thật với người dùng và các agent bước: dùng workbench_browser_navigate, workbench_browser_snapshot, workbench_browser_click/type/press, workbench_browser_screenshot và workbench_browser_tabs. Luôn dùng các công cụ trình duyệt này cho thao tác trang web và chụp snapshot mới nếu người dùng vừa tương tác trang.\n"))
	}
	req.contextText = beijingTimestamps(context.String())
	return nil
}

// resolveMentionedKnowledgeRefs merges existing session KnowledgeRefs with any
// personal knowledge bases referenced via @角色 (agent.KnowledgeBase), @SOP
// (node.KnowledgeRefs + node role agent.KnowledgeBase) or @需求 (issue.WorkflowID
// expanded to its bound SOP) in the current turn's user message, following the
// A-Union precedence rule:
//  1. Session saved.KnowledgeRefs take highest priority per ConnectorID.
//  2. @SOP node.KnowledgeRefs owned by userID come next (across multiple nodes in
//     the same SOP, mode="all" wins over "allowlist", and multiple "allowlist"
//     entries for the same ConnectorID union their Sources).
//  3. Any remaining enabled connectors owned by userID are appended with mode="all"
//     if an explicitly @-mentioned role (or an @-mentioned SOP's node role) has
//     KnowledgeBase == true.
func (h *assistantHandlers) resolveMentionedKnowledgeRefs(userID int64, projectID string, saved assistantConversation, messages []assistantMessage) ([]domain.KnowledgeRef, bool) {
	if saved.RunID != "" || saved.Shared || userID <= 0 || (saved.UserID > 0 && saved.UserID != userID) || h.deps == nil || h.deps.knowledgeSvc == nil || len(messages) == 0 {
		return saved.KnowledgeRefs, false
	}
	var lastRefs []domain.AssistantReference
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "" || messages[i].Role == "user" {
			lastRefs = messages[i].References
			break
		}
	}
	if len(lastRefs) == 0 {
		return saved.KnowledgeRefs, false
	}
	userConnectors := h.deps.knowledgeSvc.ListConnectors(userID)
	enabledByID := make(map[string]domain.KnowledgeConnector, len(userConnectors))
	for _, conn := range userConnectors {
		if conn.Enabled {
			enabledByID[conn.ID] = conn
		}
	}
	if len(enabledByID) == 0 {
		return saved.KnowledgeRefs, false
	}

	var sopNodeOrder []string
	sopNodeByConn := map[string]domain.KnowledgeRef{}
	addSOPNodeRef := func(ref domain.KnowledgeRef) {
		cid := strings.TrimSpace(ref.ConnectorID)
		if cid == "" {
			return
		}
		if _, ok := enabledByID[cid]; !ok {
			return
		}
		mode := strings.TrimSpace(ref.Mode)
		if mode == "" {
			mode = "all"
		}
		existing, exists := sopNodeByConn[cid]
		if !exists {
			sopNodeOrder = append(sopNodeOrder, cid)
			cp := domain.KnowledgeRef{ConnectorID: cid, Mode: mode}
			if mode == "allowlist" {
				cp.Sources = append([]string(nil), ref.Sources...)
			}
			sopNodeByConn[cid] = cp
			return
		}
		if existing.Mode == "all" || mode == "all" {
			sopNodeByConn[cid] = domain.KnowledgeRef{ConnectorID: cid, Mode: "all"}
			return
		}
		seenSrc := make(map[string]bool, len(existing.Sources))
		mergedSrc := append([]string(nil), existing.Sources...)
		for _, s := range existing.Sources {
			seenSrc[s] = true
		}
		for _, s := range ref.Sources {
			if !seenSrc[s] {
				seenSrc[s] = true
				mergedSrc = append(mergedSrc, s)
			}
		}
		existing.Sources = mergedSrc
		sopNodeByConn[cid] = existing
	}

	allowed := func(itemProject string, shared bool) bool {
		if projectID == "" {
			return itemProject == "" || shared
		}
		return itemProject == projectID || shared
	}

	roleToggle := false
	addSOPKnowledge := func(wf domain.WorkflowDefinition) {
		for _, node := range wf.Nodes {
			if node.Type != "agent" {
				continue
			}
			for _, nref := range node.KnowledgeRefs {
				addSOPNodeRef(nref)
			}
			if node.AgentID != "" {
				if ag, ok := h.repo.Agent(node.AgentID); ok && ag.KnowledgeBase {
					roleToggle = true
				}
			}
		}
	}
	for _, ref := range lastRefs {
		switch ref.Type {
		case "agent":
			ag, ok := h.repo.Agent(ref.ID)
			if !ok || !allowed(ag.ProjectID, ag.Shared) {
				continue
			}
			if ag.KnowledgeBase {
				roleToggle = true
			}
		case "sop":
			wf, ok := h.repo.Workflow(ref.ID)
			if !ok || !(wf.Generic || allowed(wf.ProjectID, wf.Shared)) {
				continue
			}
			addSOPKnowledge(wf)
		case "issue":
			issue, ok := h.repo.Issue(ref.ID)
			if !ok || projectID == "" || issue.ProjectID != projectID || issue.WorkflowID == "" {
				continue
			}
			wf, ok := h.repo.Workflow(issue.WorkflowID)
			if !ok || !(wf.Generic || allowed(wf.ProjectID, wf.Shared)) {
				continue
			}
			addSOPKnowledge(wf)
		}
	}
	if len(sopNodeOrder) == 0 && !roleToggle {
		return saved.KnowledgeRefs, false
	}

	seen := make(map[string]bool, len(saved.KnowledgeRefs)+len(userConnectors))
	var merged []domain.KnowledgeRef
	for _, ref := range saved.KnowledgeRefs {
		cid := strings.TrimSpace(ref.ConnectorID)
		if cid == "" || seen[cid] {
			continue
		}
		seen[cid] = true
		merged = append(merged, ref)
	}
	for _, cid := range sopNodeOrder {
		if seen[cid] {
			continue
		}
		seen[cid] = true
		merged = append(merged, sopNodeByConn[cid])
	}
	if roleToggle {
		for _, conn := range userConnectors {
			if !conn.Enabled || seen[conn.ID] {
				continue
			}
			seen[conn.ID] = true
			merged = append(merged, domain.KnowledgeRef{ConnectorID: conn.ID, Mode: "all"})
		}
	}
	changed := !equalKnowledgeRefSlice(merged, saved.KnowledgeRefs) || (len(merged) > 0 && !saved.KnowledgeRestricted)
	return merged, changed
}

func equalKnowledgeRefSlice(a, b []domain.KnowledgeRef) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].ConnectorID != b[i].ConnectorID || a[i].Mode != b[i].Mode || len(a[i].Sources) != len(b[i].Sources) {
			return false
		}
		for j := range a[i].Sources {
			if a[i].Sources[j] != b[i].Sources[j] {
				return false
			}
		}
	}
	return true
}

func (h *assistantHandlers) workbenchReferences(c *gin.Context) {
	u, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录"})
		return
	}
	project := strings.TrimSpace(c.Query("projectId"))
	if !h.workbenchProjectAllowed(c, project, u.ID) {
		c.JSON(403, gin.H{"error": "无权访问该项目"})
		return
	}
	out := []domain.AssistantReference{}
	var task *domain.Run
	if runID := strings.TrimSpace(c.Query("runId")); runID != "" {
		r, exists := h.repo.RunState(runID)
		if !exists || r.IsPersonalWorkspace() || r.ExecutionContext.ProjectID != project || !h.workbenchProjectAllowed(c, r.ExecutionContext.ProjectID, u.ID) {
			c.JSON(403, gin.H{"error": "无权访问任务"})
			return
		}
		task = &r
	}
	global := c.Query("scope") == "all"
	q := strings.ToLower(strings.TrimSpace(c.Query("q")))
	kindFilter := c.Query("type")
	allowedProjects := map[string]bool{}
	projectNames := map[string]string{}
	for _, p := range h.repo.Projects() {
		allowedProjects[p.ID] = h.workbenchProjectAllowed(c, p.ID, u.ID)
		projectNames[p.ID] = p.Name
	}
	add := func(kind, id, name, objectProject string, shared bool) {

		if task != nil && !h.taskReferenceAllowed(*task, kind, id) {
			return
		}
		if kindFilter != "" && kind != kindFilter {
			return
		}
		if global {
			if !shared && !allowedProjects[objectProject] {
				return
			}
		} else if project == "" || (objectProject != project && !shared) {
			return
		}
		if q != "" && !strings.Contains(strings.ToLower(name+" "+id+" "+projectNames[objectProject]), q) {
			return
		}
		out = append(out, domain.AssistantReference{Type: kind, ID: id, Name: name, ProjectID: objectProject, ProjectName: projectNames[objectProject]})
	}
	// A typed lookup (the confirmation card names one LOOP, repository or
	// target at a time) reads only that kind's table.
	wants := func(kind string) bool { return kindFilter == "" || kindFilter == kind }
	if wants("agent") {
		for _, v := range h.repo.Agents() {
			add("agent", v.ID, v.Name, v.ProjectID, v.Shared)
		}
	}
	if wants("sop") {
		for _, v := range h.repo.Workflows() {
			add("sop", v.ID, v.Name, v.ProjectID, v.Shared || v.Generic)
		}
	}
	if wants("skill") {
		for _, v := range h.repo.Skills() {
			add("skill", v.ID, v.Name, v.ProjectID, v.Shared)
		}
	}
	if wants("issue") {
		for _, v := range h.repo.Issues() {
			add("issue", v.ID, v.Title, v.ProjectID, false)
		}
	}
	if wants("run") {
		filter := domain.AnalyticsFilter{}
		if !global {
			filter.ProjectID = project
		}
		runs, err := h.repo.RunSummariesFor(filter, "")
		if err != nil {
			c.JSON(500, gin.H{"error": "读取运行失败"})
			return
		}
		for _, v := range runs {
			add("run", v.ID, v.WorkflowSnapshot.Name+" · "+v.ID, v.ExecutionContext.ProjectID, false)
		}
	}
	if wants("repository") {
		for _, v := range h.repo.Repositories() {
			add("repository", v.ID, v.Name, v.ProjectID, false)
		}
	}
	sortAssistantReferences(out)
	if global {
		offset, _ := strconv.Atoi(c.Query("offset"))
		items, next := pageAssistantReferences(out, offset, workbenchReferencePageSize)
		c.JSON(200, gin.H{"items": items, "nextOffset": next})
		return
	}
	c.JSON(200, out)
}

// workbenchReferencePageSize is the page size of the global reference picker.
const workbenchReferencePageSize = 30

// sortAssistantReferences orders references by name, then type, then ID.
func sortAssistantReferences(refs []domain.AssistantReference) {
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Name != refs[j].Name {
			return refs[i].Name < refs[j].Name
		}
		if refs[i].Type != refs[j].Type {
			return refs[i].Type < refs[j].Type
		}
		return refs[i].ID < refs[j].ID
	})
}

// pageAssistantReferences returns the page starting at offset (clamped into
// range) and the offset of the next page, or 0 when this is the last page.
func pageAssistantReferences(refs []domain.AssistantReference, offset, size int) ([]domain.AssistantReference, int) {
	offset = max(0, min(offset, len(refs)))
	end := min(offset+size, len(refs))
	next := 0
	if end < len(refs) {
		next = end
	}
	return refs[offset:end], next
}

func workbenchAttachmentDir(userID int64) string {
	return filepath.Join(assistantSessionRoot(userID), "attachments")
}

var localMediaPath = regexp.MustCompile(`(?:^|[\s` + "`" + `（(:：])(/[^\s` + "`" + `）)]+\.(?:png|jpe?g|gif|webp))`)

func stripLocalMediaPaths(message string) string {
	cleaned := regexp.MustCompile(`!\[[^\]]*\]\((?:/|file://)[^)]*\)`).ReplaceAllString(message, "")
	cleaned = localMediaPath.ReplaceAllString(cleaned, "")
	var lines []string
	for _, line := range strings.Split(cleaned, "\n") {
		plain := strings.Trim(strings.TrimSpace(line), "`：: \t*")
		if plain == "文件位置" || plain == "图片位置" || plain == "路径" || plain == "文件路径" {
			continue
		}
		lines = append(lines, strings.TrimRight(line, " \t"))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func saveWorkbenchImage(userID int64, name, mime string, data []byte, projectIDs ...string) (domain.AssistantAttachment, error) {
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return domain.AssistantAttachment{}, err
	}
	id := hex.EncodeToString(token)
	if len(name) > 240 {
		name = name[:240]
	}
	record := workbenchAttachmentRecord{AssistantAttachment: domain.AssistantAttachment{ID: id, Name: name, MimeType: mime, Size: int64(len(data))}}
	if len(projectIDs) > 0 {
		record.ProjectID = projectIDs[0]
	}
	dir := workbenchAttachmentDir(userID)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return domain.AssistantAttachment{}, err
	}
	if err := os.WriteFile(filepath.Join(dir, id+".bin"), data, 0600); err != nil {
		return domain.AssistantAttachment{}, err
	}
	raw, _ := json.Marshal(record)
	if err := os.WriteFile(filepath.Join(dir, id+".json"), raw, 0600); err != nil {
		os.Remove(filepath.Join(dir, id+".bin"))
		return domain.AssistantAttachment{}, err
	}
	return record.AssistantAttachment, nil
}

// saveAgentReplyFiles stores what Main Bot handed the user during the turn as
// attachments kept with the conversation's media owner.
func saveAgentReplyFiles(owner int64, files []agentReplyFile, projectID string) []domain.AssistantAttachment {
	var out []domain.AssistantAttachment
	for _, f := range files {
		item, err := saveWorkbenchImage(owner, f.Name, f.MimeType, f.Data, projectID)
		if err != nil {
			log.Printf("assistant reply file %s: %v", f.Name, err)
			continue
		}
		out = append(out, item)
	}
	return out
}

func workspaceImages(userID int64, since, until time.Time, projectIDs ...string) []domain.AssistantAttachment {
	return workspaceImagesIn(assistantCLIWorkspaceForUser(userID), userID, since, until, projectIDs...)
}

// workspaceImagesIn imports fresh generated images from a CLI workspace into
// the attachment store of owner.
func workspaceImagesIn(workspace string, owner int64, since, until time.Time, projectIDs ...string) []domain.AssistantAttachment {
	userID := owner
	dir := filepath.Join(workspace, "generated-images")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []domain.AssistantAttachment
	for _, entry := range entries {
		if entry.IsDir() || len(out) >= 4 {
			continue
		}
		name := entry.Name()
		if name != filepath.Base(name) || strings.Contains(name, "..") {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		mime := map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp"}[ext]
		if mime == "" {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.Size() == 0 || info.Size() > 8<<20 {
			continue
		}
		if !since.IsZero() && info.ModTime().Before(since.Add(-3*time.Second)) {
			continue
		}
		if !until.IsZero() && info.ModTime().After(until) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || !strings.HasPrefix(http.DetectContentType(data), "image/") {
			continue
		}
		item, err := saveWorkbenchImage(userID, name, mime, data, projectIDs...)
		if err != nil {
			continue
		}
		out = append(out, item)
	}
	return out
}

type workspaceDeck struct {
	Files  []domain.AssistantAttachment
	Slides string
}

var (
	workbuddyLink = regexp.MustCompile(`\[[^\]\n]*\]\(https?://[^)\s]*workbuddy\.cn[^)\s]*\)|https?://[^\s)]*workbuddy\.cn[^\s)]*`)
	pptxTextRun   = regexp.MustCompile(`<a:t[^>]*>([^<]*)</a:t>`)
	pptxParagraph = regexp.MustCompile(`(?s)<a:p(?:\s[^>]*)?>.*?</a:p>`)
	slideXMLName  = regexp.MustCompile(`(?:^|/)slide(\d+)\.xml$`)
)

func workspaceDecks(userID int64, since, until time.Time) workspaceDeck {
	return workspaceDecksIn(assistantSessionRoot(userID), userID, since, until)
}

// workspaceDecksIn imports fresh decks produced under a CLI session root
// (its ws and home/tmp) into the attachment store of owner.
func workspaceDecksIn(root string, owner int64, since, until time.Time) workspaceDeck {
	userID := owner
	var deck workspaceDeck
	paths := recentDeckPathsIn(root, since, until)
	if len(paths) == 0 {
		return deck
	}
	sort.Slice(paths, func(i, j int) bool {
		ai, _ := os.Stat(paths[i])
		aj, _ := os.Stat(paths[j])
		if ai == nil || aj == nil {
			return paths[i] < paths[j]
		}
		return ai.ModTime().After(aj.ModTime())
	})
	for _, path := range paths {
		if len(deck.Files) >= 2 {
			break
		}
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 8<<20 {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		name := filepath.Base(path)
		item, err := saveWorkbenchImage(userID, name, "application/vnd.openxmlformats-officedocument.presentationml.presentation", data)
		if err != nil {
			continue
		}
		deck.Files = append(deck.Files, item)
		if deck.Slides == "" {
			deck.Slides = pptxSlides(data)
		}
	}
	return deck
}

func recentDeckPathsIn(root string, since, until time.Time) []string {
	var out []string
	out = append(out, deckFilesUnder(filepath.Join(root, "ws"), 0)...)
	out = append(out, deckFilesUnder(filepath.Join(root, "home", "tmp"), 0)...)
	tmp, err := tempDirDeckFiles()
	if err != nil {
		return uniquePaths(out)
	}
	out = append(out, tmp...)
	return filterRecentRegularFiles(uniquePaths(out), since, until)
}

// tempDirDeckFiles collects pptx files directly under the system temp dir and
// inside temp subdirectories whose names look deck-related.
func tempDirDeckFiles() ([]string, error) {
	entries, err := os.ReadDir(os.TempDir())
	if err != nil {
		return nil, err
	}
	var out []string
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(os.TempDir(), name)
		if !entry.IsDir() {
			if strings.EqualFold(filepath.Ext(name), ".pptx") {
				out = append(out, path)
			}
			continue
		}
		lower := strings.ToLower(name)
		if !strings.Contains(lower, "ppt") && !strings.Contains(lower, "slide") && !strings.Contains(lower, "loopforge") {
			continue
		}
		out = append(out, deckFilesUnder(path, 0)...)
	}
	return out, nil
}

// filterRecentRegularFiles keeps regular files modified within
// [since-30s, until]; a zero since/until leaves that side unbounded.
func filterRecentRegularFiles(paths []string, since, until time.Time) []string {
	var fresh []string
	for _, path := range paths {
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if !since.IsZero() && info.ModTime().Before(since.Add(-30*time.Second)) {
			continue
		}
		if !until.IsZero() && info.ModTime().After(until) {
			continue
		}
		fresh = append(fresh, path)
	}
	return fresh
}

func deckFilesUnder(root string, depth int) []string {
	if depth > 4 {
		return nil
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil
	}
	var out []string
	for _, entry := range entries {
		if len(out) >= 8 {
			break
		}
		name := entry.Name()
		if name == "" || strings.HasPrefix(name, ".") {
			continue
		}
		path := filepath.Join(root, name)
		info, err := entry.Info()
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if entry.IsDir() {
			out = append(out, deckFilesUnder(path, depth+1)...)
			continue
		}
		if strings.EqualFold(filepath.Ext(name), ".pptx") {
			out = append(out, path)
		}
	}
	return out
}

func uniquePaths(paths []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, path := range paths {
		if path == "" || seen[path] {
			continue
		}
		seen[path] = true
		out = append(out, path)
	}
	return out
}

func pptxSlides(data []byte) string {
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ""
	}
	type slide struct {
		n    int
		text string
	}
	var slides []slide
	for _, file := range reader.File {
		m := slideXMLName.FindStringSubmatch(file.Name)
		if m == nil || strings.Contains(file.Name, "/_rels/") {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		rc, err := file.Open()
		if err != nil {
			continue
		}
		body, err := io.ReadAll(io.LimitReader(rc, 1<<20))
		rc.Close()
		if err != nil {
			continue
		}
		text := pptxSlideText(string(body))
		if text == "" {
			continue
		}
		slides = append(slides, slide{n, text})
	}
	sort.Slice(slides, func(i, j int) bool { return slides[i].n < slides[j].n })
	if len(slides) > 12 {
		slides = slides[:12]
	}
	parts := make([]string, 0, len(slides))
	for _, slide := range slides {
		parts = append(parts, slide.text)
	}
	return strings.Join(parts, "\n---\n")
}

func pptxSlideText(xml string) string {
	var lines []string
	for _, paragraph := range pptxParagraph.FindAllString(xml, -1) {
		var b strings.Builder
		for _, run := range pptxTextRun.FindAllStringSubmatch(paragraph, -1) {
			b.WriteString(run[1])
		}
		line := strings.TrimSpace(b.String())
		if line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	if len(lines) == 1 {
		return lines[0]
	}
	return lines[0] + "\n" + strings.Join(lines[1:], "\n")
}

func previewSlidesMessage(message, slides string) string {
	message = stripWorkbuddyLinks(message)
	slides = strings.TrimSpace(slides)
	if slides == "" || strings.Contains(message, "```slides") || strings.Contains(message, "```ppt") {
		return strings.TrimSpace(message)
	}
	return strings.TrimSpace(message) + "\n\n```slides\n" + slides + "\n```"
}

func stripWorkbuddyLinks(message string) string {
	cleaned := workbuddyLink.ReplaceAllString(message, "")
	var lines []string
	for _, line := range strings.Split(cleaned, "\n") {
		plain := strings.Trim(strings.TrimSpace(line), "`：:* \t-")
		if plain == "已上传到你的资料库" || plain == "点击打开" {
			continue
		}
		lines = append(lines, strings.TrimRight(line, " \t"))
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func materializeWorkspaceImages(ownerID int64, conv *assistantConversation, canImport func() bool) bool {
	if conv == nil {
		return false
	}
	// Most conversations have no legacy media. Only look up the generation
	// once an attachment actually needs recovery.
	idle := sync.OnceValue(canImport)
	seen := map[string]bool{}
	changed := false
	for i := range conv.Messages {
		message := &conv.Messages[i]
		hasImage := false
		for _, item := range message.Attachments {
			seen[item.Name] = true
			if strings.HasPrefix(item.MimeType, "image/") {
				hasImage = true
			}
		}
		if message.Role != "assistant" {
			continue
		}
		if hasImage {
			if cleaned := stripMediaPathsInContent(message.Content); cleaned != message.Content && idle() {
				message.Content = cleaned
				changed = true
			}
			continue
		}
		if attachWorkspaceDeck(ownerID, message, seen, idle) {
			changed = true
		}
		if !strings.Contains(message.Content, "generated-images") && !strings.Contains(message.Content, ".png") && !strings.Contains(message.Content, ".jpg") && !strings.Contains(message.Content, ".webp") {
			continue
		}
		if !idle() {
			return false
		}
		since := message.CreatedAt.Add(-3 * time.Minute)
		if message.StartedAt != nil && !message.StartedAt.IsZero() {
			since = message.StartedAt.Add(-3 * time.Second)
		}
		until := message.CreatedAt.Add(2 * time.Minute)
		var fresh []domain.AssistantAttachment
		for _, item := range workspaceImages(ownerID, since, until, conv.ProjectID) {
			if seen[item.Name] {
				continue
			}
			seen[item.Name] = true
			fresh = append(fresh, item)
		}
		if len(fresh) == 0 {
			continue
		}
		message.Attachments = append(message.Attachments, fresh...)
		message.Content = stripMediaPathsInContent(message.Content)
		changed = true
	}
	return changed
}

func attachWorkspaceDeck(ownerID int64, message *assistantMessage, seen map[string]bool, idle func() bool) bool {
	if message == nil || strings.Contains(message.Content, "```slides") || strings.Contains(message.Content, "```ppt") {
		return false
	}
	plain := message.Content
	var payload map[string]json.RawMessage
	var text string
	if json.Unmarshal([]byte(message.Content), &payload) == nil {
		if raw, ok := payload["message"]; ok {
			_ = json.Unmarshal(raw, &text)
			plain = text
		}
	}
	lower := strings.ToLower(plain)
	if !strings.Contains(lower, "ppt") && !strings.Contains(plain, "幻灯") && !strings.Contains(lower, "workbuddy") && !strings.Contains(lower, "slides") {
		return false
	}
	since := message.CreatedAt.Add(-3 * time.Minute)
	if message.StartedAt != nil && !message.StartedAt.IsZero() {
		since = message.StartedAt.Add(-3 * time.Second)
	}
	if !idle() {
		return false
	}
	deck := workspaceDecks(ownerID, since, message.CreatedAt.Add(2*time.Minute))
	if deck.Slides == "" && len(deck.Files) == 0 {
		return false
	}
	next := previewSlidesMessage(plain, deck.Slides)
	changed := next != plain
	if changed {
		if payload != nil {
			encoded, err := json.Marshal(next)
			if err != nil {
				return false
			}
			payload["message"] = encoded
			out, err := json.Marshal(payload)
			if err != nil {
				return false
			}
			message.Content = string(out)
		} else {
			message.Content = next
		}
	}
	for _, item := range deck.Files {
		if seen[item.Name] {
			continue
		}
		seen[item.Name] = true
		message.Attachments = append(message.Attachments, item)
		changed = true
	}
	return changed
}

func stripMediaPathsInContent(content string) string {
	var payload map[string]json.RawMessage
	if json.Unmarshal([]byte(content), &payload) != nil {
		return content
	}
	raw, ok := payload["message"]
	if !ok {
		return content
	}
	var message string
	if json.Unmarshal(raw, &message) != nil {
		return content
	}
	cleaned := stripLocalMediaPaths(message)
	if cleaned == message {
		return content
	}
	encoded, err := json.Marshal(cleaned)
	if err != nil {
		return content
	}
	payload["message"] = encoded
	out, err := json.Marshal(payload)
	if err != nil {
		return content
	}
	return string(out)
}
func validWorkbenchAttachmentID(id string) bool {
	if len(id) != 32 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}
func loadWorkbenchAttachment(userID int64, id string) (workbenchAttachmentRecord, string, error) {
	var record workbenchAttachmentRecord
	if !validWorkbenchAttachmentID(id) {
		return record, "", os.ErrNotExist
	}
	dir := workbenchAttachmentDir(userID)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return record, "", err
	}
	defer root.Close()
	// Keep metadata reads inside the owner's attachment directory, including
	// when a stored file has been replaced by a symbolic link.
	raw, err := root.ReadFile(id + ".json")
	if err != nil {
		return record, "", err
	}
	if err = json.Unmarshal(raw, &record); err != nil {
		return record, "", err
	}
	return record, filepath.Join(dir, id+".bin"), nil
}

func openWorkbenchAttachment(userID int64, id string) (workbenchAttachmentRecord, *os.File, error) {
	record, path, err := loadWorkbenchAttachment(userID, id)
	if err != nil {
		return record, nil, err
	}
	file, err := os.OpenInRoot(workbenchAttachmentDir(userID), filepath.Base(path))
	return record, file, err
}

// removeWorkbenchAttachment deletes the file and metadata of one attachment
// from the owner's attachment directory and reports whether anything was
// removed. Only well-formed ids are accepted and removal goes through
// os.Root, so nothing outside that directory is touched.
func removeWorkbenchAttachment(userID int64, id string) bool {
	if userID <= 0 || !validWorkbenchAttachmentID(id) {
		return false
	}
	root, err := os.OpenRoot(workbenchAttachmentDir(userID))
	if err != nil {
		return false
	}
	defer root.Close()
	removed := false
	for _, name := range []string{id + ".bin", id + ".json"} {
		if err := root.Remove(name); err == nil {
			removed = true
		} else if !errors.Is(err, os.ErrNotExist) {
			log.Printf("remove attachment %s of user %d: %v", name, userID, err)
		}
	}
	return removed
}

func (h *assistantHandlers) uploadAttachment(c *gin.Context) {
	u, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录"})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, workbenchAttachmentLimit+(1<<20))
	if err := c.Request.ParseMultipartForm(workbenchAttachmentLimit); err != nil {
		c.JSON(413, gin.H{"error": "附件不能超过 10 MB"})
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	project := strings.TrimSpace(c.PostForm("projectId"))
	if !h.workbenchProjectAllowed(c, project, u.ID) {
		c.JSON(403, gin.H{"error": "无权访问该项目"})
		return
	}
	f, header, err := c.Request.FormFile("file")
	if err != nil {
		c.JSON(400, gin.H{"error": "请选择文件"})
		return
	}
	defer f.Close()
	name := filepath.Base(strings.ReplaceAll(header.Filename, "\\", "/"))
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(name))) {
	case ".crdownload", ".part", ".partial", ".download":
		c.JSON(http.StatusBadRequest, gin.H{"error": "文件尚未下载完成，请等待下载结束后再上传。"})
		return
	}
	data, err := io.ReadAll(io.LimitReader(f, workbenchAttachmentLimit+1))
	if err != nil || len(data) > workbenchAttachmentLimit {
		c.JSON(413, gin.H{"error": "附件不能超过 10 MB"})
		return
	}
	if len(data) == 0 {
		c.JSON(400, gin.H{"error": "不能上传空文件"})
		return
	}
	token := make([]byte, 16)
	if _, err = rand.Read(token); err != nil {
		c.JSON(500, gin.H{"error": "创建附件失败"})
		return
	}
	id := hex.EncodeToString(token)
	if len(name) > 240 {
		name = name[:240]
	}
	record := workbenchAttachmentRecord{AssistantAttachment: domain.AssistantAttachment{ID: id, Name: name, MimeType: http.DetectContentType(data), Size: int64(len(data))}, ProjectID: project}
	dir := workbenchAttachmentDir(u.ID)
	if err = os.MkdirAll(dir, 0700); err == nil {
		err = os.WriteFile(filepath.Join(dir, id+".bin"), data, 0600)
	}
	raw, _ := json.Marshal(record)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, id+".json"), raw, 0600)
	}
	if err != nil {
		os.Remove(filepath.Join(dir, id+".bin"))
		c.JSON(500, gin.H{"error": "保存附件失败"})
		return
	}
	c.JSON(201, record.AssistantAttachment)
}

// transcriptAttachmentOwner reports who uploaded attachmentID according to the
// session transcript: the author of the message listing it, falling back to the
// session owner for messages without an author. The last listing wins.
func transcriptAttachmentOwner(session domain.AssistantSession, attachmentID string) (int64, bool) {
	var owner int64
	found := false
	for _, message := range session.Messages {
		for _, a := range message.Attachments {
			if a.ID == attachmentID {
				owner = message.AuthorID
				if owner == 0 {
					owner = session.UserID
				}
				found = true
			}
		}
	}
	return owner, found
}

func (h *assistantHandlers) downloadAttachment(c *gin.Context) {
	u, ok := h.requestUser(c.Request, true)
	if !ok {
		c.JSON(401, gin.H{"error": "请先登录"})
		return
	}
	ownerID := u.ID
	readOnly, sessionProject := false, ""
	if sessionID := c.Query("sessionId"); sessionID != "" {
		owner, shared, viewOnly, err := h.conversationReadScope(c, sessionID, u.ID)
		if err != nil {
			c.JSON(403, gin.H{"error": err.Error()})
			return
		}
		if shared {
			readOnly = viewOnly
			session, _ := h.repo.AssistantSession(owner, sessionID)
			sessionProject = session.ProjectID
			transcriptOwner, found := transcriptAttachmentOwner(session, c.Param("id"))
			if found {
				ownerID = transcriptOwner
			}
			// The uploader may fetch a file the transcript does not list yet: a
			// just-sent message renders its attachments while the generation request
			// that persists them is still in flight. Project scope stays enforced by
			// the permission checks below.
			if !found {
				record, _, loadErr := loadWorkbenchAttachment(u.ID, c.Param("id"))
				if loadErr != nil || (sessionProject != "" && record.ProjectID != "" && record.ProjectID != sessionProject) {
					c.JSON(404, gin.H{"error": "附件不在此共享会话中"})
					return
				}
				ownerID = u.ID
			}
		}
	}
	record, file, err := openWorkbenchAttachment(ownerID, c.Param("id"))
	if err != nil {
		c.JSON(404, gin.H{"error": "附件不存在"})
		return
	}
	defer file.Close()
	// A viewer may only fetch files that are part of the transcript itself.
	if readOnly && record.ProjectID != "" && record.ProjectID != sessionProject || !readOnly && !h.workbenchProjectAllowed(c, record.ProjectID, u.ID) {
		c.JSON(403, gin.H{"error": "无权访问该项目"})
		return
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		c.JSON(404, gin.H{"error": "附件不存在"})
		return
	}
	c.Header("X-Content-Type-Options", "nosniff")
	if assistantImageMIME(record.MimeType) {
		// IDs are immutable. Revalidate access before permitting a browser to reuse either representation.
		id := c.Param("id")
		c.Header("Cache-Control", "private, no-cache")
		c.Header("ETag", strconv.Quote(id))
		if c.Query("view") == "thumbnail" && thumbnailImageType(record.MimeType) {
			thumbTag := strconv.Quote(id + "-thumbnail-v1")
			// The preview tag is only issued after a preview was built, and the original never
			// changes, so a matching validator can be answered without decoding the image again.
			if attachmentETagMatches(c.Request.Header.Values("If-None-Match"), thumbTag) {
				c.Header("ETag", thumbTag)
				// ServeContent reads only the first If-None-Match line. Pass the matched tag
				// so it checks higher-priority preconditions without reading the image.
				req := c.Request.Clone(c.Request.Context())
				req.Header.Set("If-None-Match", thumbTag)
				http.ServeContent(c.Writer, req, "", info.ModTime(), bytes.NewReader(nil))
				return
			}
			thumb := h.attachmentThumbnail(ownerID, id, file, info.Size())
			if len(thumb) != 0 {
				c.Header("ETag", thumbTag)
				c.Header("Content-Type", http.DetectContentType(thumb))
				c.Header("Content-Disposition", "inline")
				http.ServeContent(c.Writer, c.Request, "", info.ModTime(), bytes.NewReader(thumb))
				return
			}
		}
	} else {
		c.Header("Cache-Control", "private, no-store")
	}
	c.Header("Content-Type", record.MimeType)
	c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": record.Name}))
	http.ServeContent(c.Writer, c.Request, record.Name, info.ModTime(), file)
}

// taskReferenceAllowed extends taskWorkbenchReferenceAllowed to skills: a
// task discussion may only name skills bound to the task's roles.
func (h *assistantHandlers) taskReferenceAllowed(r domain.Run, kind, id string) bool {
	if kind != "skill" {
		return taskWorkbenchReferenceAllowed(r, kind, id)
	}
	for _, n := range r.WorkflowSnapshot.Nodes {
		if role, ok := h.repo.Agent(n.AgentID); ok && n.AgentID != "" && slices.Contains(role.Skills, id) {
			return true
		}
	}
	return false
}

// A task discussion cannot recruit roles or context from unrelated workflows.
func taskWorkbenchReferenceAllowed(r domain.Run, kind, id string) bool {
	switch kind {
	case "agent":
		for _, n := range r.WorkflowSnapshot.Nodes {
			if n.AgentID == id && id != "" {
				return true
			}
		}
	case "run":
		return id == r.ID
	case "sop":
		return id == r.WorkflowID
	case "issue":
		return id != "" && id == r.ExecutionContext.IssueID
	case "repository":
		for _, v := range r.RepositoryContexts() {
			if v.RepositoryID == id && id != "" {
				return true
			}
		}
	}
	return false
}

func runNodeAgentID(r domain.Run, id string) string {
	for _, n := range r.WorkflowSnapshot.Nodes {
		if n.ID == id {
			return n.AgentID
		}
	}
	return ""
}

func workflowVisibleToProject(wf domain.WorkflowDefinition, project string) bool {
	project = strings.TrimSpace(project)
	return project != "" && (wf.Generic || wf.ProjectID == project || wf.Shared)
}

func (h *assistantHandlers) issueBoundSOPs(issue domain.Issue, languages ...locale.Language) []gin.H {
	lang := locale.Chinese
	if len(languages) > 0 {
		lang = languages[0]
	}
	if issue.WithoutSOP() {
		return nil
	}
	bindings := issue.EffectiveSOPBindings()
	if len(bindings) == 0 {
		return nil
	}
	out := make([]gin.H, 0, len(bindings))
	for _, b := range bindings {
		wf, ok := h.repo.Workflow(b.WorkflowID)
		if ok && !workflowVisibleToProject(wf, issue.ProjectID) {
			continue
		}
		item := gin.H{"workflowId": b.WorkflowID}
		if ok && strings.TrimSpace(wf.Name) != "" {
			item["name"] = strings.TrimSpace(wf.LocalizedTemplate(lang).Name)
		}
		out = append(out, item)
	}
	return out
}

func (h *assistantHandlers) issueBoundSOPLabels(issue domain.Issue, lang locale.Language) []string {
	if issue.WithoutSOP() {
		return nil
	}
	bindings := issue.EffectiveSOPBindings()
	if len(bindings) == 0 {
		return nil
	}
	out := make([]string, 0, len(bindings))
	for _, b := range bindings {
		wf, ok := h.repo.Workflow(b.WorkflowID)
		if ok && !workflowVisibleToProject(wf, issue.ProjectID) {
			continue
		}
		if ok && strings.TrimSpace(wf.Name) != "" {
			out = append(out, fmt.Sprintf(lang.Text("%s（%s）", "%s (%s)"), strings.TrimSpace(wf.LocalizedTemplate(lang).Name), b.WorkflowID))
		} else {
			out = append(out, b.WorkflowID)
		}
	}
	return out
}

// workspaceTurnContext tells Main Bot which workspace the conversation is
// bound to, which environments it used before, and what the requirements in
// play already delivered, so it resumes the right work instead of following @
// mentions mechanically.
func (h *assistantHandlers) workspaceTurnContext(req *assistantRequest, user domain.User) string {
	session, ok := h.repo.AssistantSession(assistantStorageOwner(h.repo, req.SessionID, user.ID), req.SessionID)
	if ok && (session.Shared || session.RunID != "") {
		return ""
	}
	var b strings.Builder
	if ok {
		current, bound := h.repo.RunState(session.WorkspaceRunID)
		bound = bound && conversationMayBind(session, current, req.ProjectID)
		if bound {
			fmt.Fprintf(&b, req.language.Text("本对话当前绑定的工作区：%s。", "Workspace bound to this conversation: %s. ", "Workspace đang gắn với hội thoại này: %s. "), describeConversationWorkspace(current, req.language))
			if !current.IsWorkspace() {
				b.WriteString(borrowedSOPNotice(current, req.language))
			} else if req.ProjectID != "" {
				b.WriteString(req.language.Text("从这里派发 LOOP 会复用该工作区。如果本轮仍在使用它，派发后先结束回复，LOOP 会在工作区释放后开始。", "Dispatching a LOOP here reuses this workspace. If the current turn still uses it, finish the turn after dispatch so the LOOP can start when it is released.", "Giao việc LOOP từ đây sẽ tái sử dụng workspace này. Nếu lượt hiện tại vẫn đang dùng workspace, hãy kết thúc lượt sau khi giao để LOOP bắt đầu khi workspace được giải phóng."))
			}
			b.WriteString("\n")
		}
		others := []string{}
		for _, id := range ownWorkspaceRunIDs(session) {
			if run, ok := h.repo.RunState(id); ok && id != session.WorkspaceRunID && run.IsWorkspace() && conversationMayBind(session, run, req.ProjectID) {
				others = append(others, "- "+describeConversationWorkspace(run, req.language))
			}
		}
		if len(others) > 0 {
			b.WriteString(req.language.Text("本对话之前在其他运行环境开过的工作区（传它的 sandboxProfileId 或 workspaceRunId 切回，文件和已克隆的仓库都在）：\n", "Other workspaces from this conversation (pass sandboxProfileId or workspaceRunId to resume with the same files and clones):\n", "Các workspace khác từ hội thoại này (truyền sandboxProfileId hoặc workspaceRunId để quay lại với đầy đủ tệp và kho mã đã clone):\n") + strings.Join(others, "\n") + "\n")
		}
	}
	issues := []string{}
	for _, issue := range turnIssues(h.deps, req.ProjectID, session.IssueID, lastMessageReferences(req.Messages)) {
		line := fmt.Sprintf(req.language.Text("- 需求 %s「%s」", "- Requirement %s: %q", "- Yêu cầu %s: %q"), issue.ID, truncateRunes(issue.Title, 60))
		if run, ok := issueSOPRun(h.deps, req.ProjectID, issue.ID); ok {
			line += fmt.Sprintf(req.language.Text("：跑过 LOOP，最近一次运行 %s（%s）", ". Latest LOOP run %s (%s)", ". Lượt LOOP gần nhất %s (%s)"), run.ID, run.Status)
			if branches := sopWorkBranches(run); branches != "" {
				line += req.language.Text("，工作分支 ", ", work branches ", ", nhánh làm việc ") + branches
			}
		} else {
			line += req.language.Text("：没跑过 LOOP", ". No prior LOOP run", ". Chưa chạy LOOP trước đó")
		}
		if issue.WithoutSOP() {
			line += req.language.Text("；交付方式：不使用 LOOP（在对话里澄清并直接改代码）", "; delivery method: implement directly in the conversation workspace", "; cách bàn giao: triển khai trực tiếp trong workspace hội thoại (không dùng LOOP)")
		} else if labels := h.issueBoundSOPLabels(issue, req.language); len(labels) > 0 {
			line += req.language.Text("；已绑定 LOOP：", "; bound LOOPs: ", "; LOOP đã gắn: ") + strings.Join(labels, " → ")
		}
		issues = append(issues, line)
	}
	if len(issues) > 0 {
		b.WriteString(req.language.Text("本条消息 @ 的需求和本会话关联的主需求：\n", "Requirements mentioned in this turn and the primary linked requirement:\n", "Các yêu cầu được nhắc trong lượt này và yêu cầu chính của hội thoại:\n") + strings.Join(issues, "\n") + "\n")
		b.WriteString(req.language.Text("如果需求已绑定 LOOP，说明用户已选定按该 LOOP 交付，不要再反问用户「直接改代码还是走 LOOP」或要求重新选择交付方式；用户只 @ 需求或要求澄清/分析需求时，直接结合需求描述（需要核对代码现状时可先打开工作区查看）指出模糊点、边界条件或验收标准来澄清，若需求已足够清晰则直接给出评估，并说明可先更新需求（issues_save）或准备就绪后按已绑定的 LOOP 派发（issues_dispatch）。", "A bound LOOP is the selected delivery method. For questions or clarification, read the requirement and use the workspace to check code when needed. Clarify ambiguity, boundaries, and acceptance criteria, or give an assessment if the requirement is clear. After clarification, offer to update the requirement (issues_save) or dispatch the bound LOOP (issues_dispatch) when ready. ", "Yêu cầu đã gắn sẵn LOOP bàn giao. Khi phân tích hoặc làm rõ, hãy đọc mô tả yêu cầu (mở workspace kiểm tra mã khi cần) để nêu điểm chưa rõ, biên điều kiện và tiêu chí nghiệm thu, hoặc đánh giá nếu đã rõ. Sau đó đề xuất cập nhật yêu cầu (issues_save) hoặc giao chạy LOOP (issues_dispatch) khi sẵn sàng. ") + clarificationDispatchPrompt(req.language) + req.language.Text("如果需求标记为不使用 LOOP，默认围绕澄清和在对话工作区直接实现协作，不要主动建议改走 LOOP。\n", "For a requirement set to direct delivery, focus on clarification and implementation in the conversation workspace.\n", "Với yêu cầu chọn bàn giao trực tiếp, tập trung làm rõ và triển khai thẳng trong workspace hội thoại.\n"))
	}
	if b.Len() == 0 {
		return ""
	}
	b.WriteString(req.language.Text("按用户这条消息实际要处理的事决定（@ 只是线索）：只在要看或改代码、跑命令时才进入工作区；工作区按运行环境区分，当前环境合适就直接用，需要别的语言或工具链再传 sandboxProfileId 切换。创建文件和运行命令可直接在工作区完成。需要已有仓库时在工作区内自行 git clone 和切换分支。要直接恢复并接着某次 LOOP 运行的现场继续干活（保留未推送修改和产物，或改完后回 LOOP 重跑测试节点/继续执行），打开工作区时传入该 LOOP 的 workspaceRunId（与当前对话在同一执行机器时直接复用原工作区，已回收时自动恢复快照；不在同一执行机器时如实告知用户需要在哪台执行机器下新建对话）。", "Follow the current request. Mentions supply context. Open the workspace when you need to read or edit code or run commands. Keep a suitable current environment or pass sandboxProfileId if a different toolchain is needed. Create files and run commands in the workspace. Clone and check out existing repositories there as needed. To continue an existing LOOP with its unpushed work and artifacts, open workspaceRunId on the same execution machine. A reclaimed workspace is restored from its snapshot. If the execution machine differs, tell the user where to start the conversation.", "Xử lý theo đúng yêu cầu hiện tại (các thẻ @ là ngữ cảnh). Chỉ mở workspace khi cần đọc/sửa mã hoặc chạy lệnh. Giữ nguyên môi trường phù hợp hoặc truyền sandboxProfileId nếu cần toolchain khác. Có thể tạo tệp, chạy lệnh, git clone và chuyển nhánh trong workspace. Để làm tiếp hiện trường một lượt chạy LOOP cũ, truyền workspaceRunId của LOOP đó khi mở workspace; nếu khác máy thực thi, thông báo rõ cho người dùng máy cần tạo hội thoại mới."))
	return b.String()
}

// dispatchClarificationGuide tells Main Bot that issues_dispatch freezes only
// what the issue stores, so answers given in the conversation must travel in
// body.clarification.
const dispatchClarificationGuide = "issues_dispatch 只冻结需求标题、描述和需求上已保存的澄清结论，不会带上本对话的内容；在本对话里和用户澄清过问题时，派发必须把确认的结论和用户的逐条答复写进 body.clarification（问题与答复成对写，原样保留用户给的数值、范围和取舍），没有写入就不要对用户说澄清结果已下发或已在输入中。"

func clarificationDispatchPrompt(lang locale.Language) string {
	return lang.Text(dispatchClarificationGuide, "issues_dispatch stores the requirement title, description, and saved clarification. It does not copy this conversation. When dispatching after clarification here, include the confirmed conclusions and the user's question/answer pairs in body.clarification. Preserve their exact numbers, scope, and decisions. Only say the clarification was included after verifying it. ")
}

// sopWorkBranches lists the work branches a LOOP run pushed, as repo:branch.
func sopWorkBranches(run domain.Run) string {
	out := []string{}
	for _, rc := range run.RepositoryContexts() {
		if branch := strings.TrimSpace(rc.WorkBranch); branch != "" {
			out = append(out, rc.Name+":"+branch)
		}
	}
	return strings.Join(out, "、")
}

func describeConversationWorkspace(run domain.Run, lang locale.Language) string {
	if !run.IsWorkspace() {
		return fmt.Sprintf(lang.Text("需求 %s 的 LOOP 运行 %s（%s）", "Requirement %s, LOOP run %s (%s)", "Yêu cầu %s, lượt LOOP %s (%s)"), run.ExecutionContext.IssueID, run.ID, run.Status)
	}
	state := lang.Text("在线", "online", "trực tuyến")
	if !run.WorkspaceCleanedAt.IsZero() {
		state = lang.Text("已回收，切回时恢复快照", "reclaimed; restore its snapshot on resume", "đã thu hồi; khôi phục từ ảnh chụp khi quay lại")
	}
	extra := ""
	if repos := run.RepositoryContexts(); len(repos) > 0 {
		names := []string{}
		for _, rc := range repos {
			names = append(names, rc.Name)
		}
		extra = lang.Text("，预检出仓库 ", ", checked-out repositories ", ", kho mã đã checkout sẵn ") + strings.Join(names, "、")
	}
	return fmt.Sprintf(lang.Text("对话工作区 %s（运行环境 %s%s，%s）", "Conversation workspace %s (environment %s%s, %s)", "Workspace hội thoại %s (môi trường %s%s, %s)"), run.ID, run.WorkflowSnapshot.SandboxProfileID, extra, state)
}

// linkMentionedIssue links an ordinary project conversation without a
// linked issue to an issue the current message mentions, preferring the one
// with the newest LOOP run, so later turns that mention no issue still offer it.
// It returns the note for Main Bot, or "" when nothing changed.
func (h *assistantHandlers) linkMentionedIssue(req *assistantRequest, user domain.User) string {
	if len(req.Messages) == 0 {
		return ""
	}
	ownerID := assistantStorageOwner(h.repo, req.SessionID, user.ID)
	session, ok := h.repo.AssistantSession(ownerID, req.SessionID)
	// Scheduled references belong to each execution and must not become a
	// persistent issue binding when a fixed session is reused.
	if !ok || session.Shared || session.Source == domain.AssistantSourceScheduled || session.RunID != "" || session.IssueID != "" {
		return ""
	}
	issueID := ""
	var newest domain.Run
	for _, issue := range turnIssues(h.deps, req.ProjectID, "", lastMessageReferences(req.Messages)) {
		if issueID == "" {
			issueID = issue.ID
		}
		if run, ok := issueSOPRun(h.deps, req.ProjectID, issue.ID); ok && (newest.ID == "" || run.CreatedAt.After(newest.CreatedAt)) {
			newest, issueID = run, issue.ID
		}
	}
	if issueID == "" {
		return ""
	}
	linked, err := h.repo.LinkAssistantSessionIssue(ownerID, req.SessionID, issueID)
	if err != nil {
		log.Printf("link conversation %s to issue %s: %v", req.SessionID, issueID, err)
	}
	if !linked {
		return ""
	}
	req.linkedIssueID = issueID
	return req.language.Text("需求 "+issueID+" 已设为本会话的关联主需求。", "The primary requirement for this conversation is now "+issueID+".")
}
