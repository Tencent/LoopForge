package domain

import (
	"agentflow/internal/locale"
	"fmt"
	"strings"
)

// AnalyzeAssistantDiagnostics is deterministic and works on an exported file
// without database access. It separates terminal facts from unknown causes.
func AnalyzeAssistantDiagnostics(d *AssistantDiagnostics, languages ...locale.Language) {
	lang := locale.Chinese
	if len(languages) > 0 {
		lang = languages[0]
	}
	if d == nil || d.Version < 2 {
		return
	}
	a := &AssistantDiagnosticAssessment{Outcome: "undetermined", Summary: lang.Text("现有证据不足以确认失败原因", "The available evidence does not establish the cause.", "Bằng chứng hiện có chưa đủ để kết luận nguyên nhân thất bại.")}
	d.Assessment = a
	d.Coverage = []string{
		lang.Text("采集平台生命周期、CLI 进程状态、原生错误元数据及工具调用状态；内容为脱敏后的有限片段。", "Evidence includes platform lifecycle, CLI process state, native error metadata, and tool status. Excerpts are limited and sanitized.", "Bằng chứng gồm vòng đời nền tảng, trạng thái tiến trình CLI, siêu dữ liệu lỗi gốc và trạng thái công cụ; các đoạn trích đã được giới hạn và che dữ liệu nhạy cảm."),
		lang.Text("未采集提示词、思考正文、工具参数、成功工具输出、完整 stdout、环境变量或凭证。", "The report omits prompts, reasoning, tool arguments, successful tool output, full stdout, environment variables, and credentials.", "Báo cáo không thu thập prompt, nội dung suy luận, tham số công cụ, đầu ra công cụ thành công, toàn bộ stdout, biến môi trường hoặc thông tin xác thực."),
		lang.Text("CLI 未暴露的内部网络等待、死锁或上游账号状态无法从本文件确认。", "The report cannot establish internal network waits, deadlocks, or provider account status withheld by the CLI.", "Báo cáo không thể xác nhận tình trạng chờ mạng nội bộ, deadlock hoặc trạng thái tài khoản phía trên mà CLI không tiết lộ."),
	}
	requestIDs := map[string]bool{}
	traceIDs := map[string]bool{}
	pending := analyzeDiagnosticTools(d, a, requestIDs, traceIDs, lang)
	hasEarlyError := false
	for i := range d.Attempts {
		attempt := &d.Attempts[i]
		if attempt.CLIVersion == "" {
			a.Unknowns = appendUniqueDiagnostic(a.Unknowns, lang.Text("未采集到 CLI 版本。", "The CLI version was not recorded.", "Chưa ghi nhận được phiên bản CLI."))
		}
		if attempt.ExitCode != nil {
			a.Evidence = append(a.Evidence, fmt.Sprintf(lang.Text("调用 %s 的进程退出码为 %d，协议结果为 %s", "Attempt %s exited with code %d. Protocol result: %s.", "Lần thử %s kết thúc với mã thoát %d; kết quả giao thức: %s."), attempt.ID, *attempt.ExitCode, attempt.Status))
		}
		if attempt.FirstError != nil {
			hasEarlyError = true
			desc := attempt.FirstError.Kind
			if attempt.FirstError.StatusCode > 0 {
				desc = fmt.Sprintf("%s (HTTP %d)", desc, attempt.FirstError.StatusCode)
			}
			if attempt.FirstError.RequestID != "" {
				requestIDs[attempt.FirstError.RequestID] = true
			}
			if attempt.FirstError.TraceID != "" {
				traceIDs[attempt.FirstError.TraceID] = true
			}
			a.Evidence = append(a.Evidence, fmt.Sprintf(lang.Text("调用 %s 首次捕获异常事件：%s", "First captured error event in attempt %s: %s", "Sự kiện lỗi đầu tiên ghi nhận ở lần thử %s: %s"), attempt.ID, desc))
		}
		if p := attempt.Process; p != nil {
			if p.State == "start_failed" {
				a.Evidence = append(a.Evidence, fmt.Sprintf(lang.Text("调用 %s 的 CLI 进程启动失败", "The CLI process failed to start for attempt %s.", "Tiến trình CLI không khởi động được cho lần thử %s."), attempt.ID))
			}
			if p.Signal != "" {
				a.Evidence = append(a.Evidence, lang.Text("调用 ", "Attempt ", "Lần thử ")+attempt.ID+lang.Text(" 收到进程信号 ", " received process signal ", " nhận tín hiệu tiến trình ")+p.Signal)
				a.Unknowns = appendUniqueDiagnostic(a.Unknowns, lang.Text("进程信号不能单独证明 OOM、管理员操作或宿主机故障。", "A process signal alone does not establish an out-of-memory condition, administrator action, or host failure.", "Riêng tín hiệu tiến trình chưa đủ để chứng minh tình trạng tràn bộ nhớ (OOM), thao tác quản trị viên hay lỗi máy chủ."))
			}
			if (p.State == "running" || p.State == "unknown_after_interruption") && d.Status != "running" {
				p.State = "unknown_after_interruption"
				a.Evidence = append(a.Evidence, fmt.Sprintf(lang.Text("调用 %s 在平台记录结束前仍处于运行态，未收到进程退出事件", "Attempt %s was still running when platform records stopped. There was no exit event.", "Lần thử %s vẫn đang chạy khi bản ghi nền tảng dừng; chưa có sự kiện thoát tiến trình."), attempt.ID))
			}
			if (d.Status == "running" || d.Status == "cancelled" || d.Status == "interrupted") && p.State != "start_failed" && p.StdoutLines == 0 && p.StderrLines == 0 {
				a.Evidence = append(a.Evidence, fmt.Sprintf(lang.Text("调用 %s 的 CLI 进程已启动（PID %d），但尚未产生任何 stdout/stderr 输出", "The CLI started for attempt %s (PID %d) with no stdout or stderr yet.", "CLI đã khởi động cho lần thử %s (PID %d) nhưng chưa có đầu ra stdout hay stderr."), attempt.ID, p.PID))
			}
		}
		for _, e := range attempt.Events {
			if e.RequestID != "" {
				requestIDs[e.RequestID] = true
			}
			if e.TraceID != "" {
				traceIDs[e.TraceID] = true
			}
		}
	}
	if d.Termination != nil {
		switch d.Termination.Code {
		case "USER_CANCELLED":
			a.Outcome = "cancelled_by_user"
			if hasEarlyError {
				a.Evidence = append(a.Evidence, lang.Text("用户停止前已捕获到 CLI 或上游错误（详见 firstError），可能是导致等待过久的原因", "A CLI or provider error was recorded before the user stopped the turn. See firstError for a possible cause of the delay.", "Đã ghi nhận lỗi CLI hoặc dịch vụ phía trên trước khi người dùng dừng lượt (xem firstError để biết nguyên nhân có thể gây chờ lâu)."))
			}
		case "USER_STEER":
			a.Outcome = "redirected_by_user"
		default:
			a.Outcome = "termination_recorded"
		}
		a.Summary = d.Termination.Message
		a.Evidence = append(a.Evidence, lang.Text("平台记录的结束原因：", "Termination code: ", "Mã kết thúc nền tảng ghi nhận: ")+d.Termination.Code)
		if d.Termination.Code == "CHECKPOINT_LOST" {
			if d.LastCheckpointAt != nil {
				a.Evidence = append(a.Evidence, lang.Text("最后一次运行实例心跳时间：", "Last instance heartbeat: ", "Heartbeat cuối cùng của instance chạy: ")+d.LastCheckpointAt.UTC().Format("2006-01-02T15:04:05Z"))
			}
			a.Unknowns = appendUniqueDiagnostic(a.Unknowns, lang.Text("只确认平台未继续保存执行状态；无法仅凭此记录区分进程崩溃、服务重启、OOM 或数据库写入中断。", "The platform stopped saving execution state. This report cannot distinguish a crash, restart, out-of-memory condition, or interrupted database write.", "Nền tảng đã ngừng lưu trạng thái thực thi; không thể chỉ dựa vào bản ghi này để phân biệt sập tiến trình, khởi động lại dịch vụ, OOM hay gián đoạn ghi cơ sở dữ liệu."))
			a.NextSteps = appendUniqueDiagnostic(a.NextSteps, lang.Text("按 environment.instanceId、generationId 和 lastCheckpointAt 查询平台与宿主机日志。", "Search platform and host logs using environment.instanceId, generationId, and lastCheckpointAt.", "Tra cứu log nền tảng và máy chủ bằng environment.instanceId, generationId và lastCheckpointAt."))
		}
	} else {
		switch d.Status {
		case "completed":
			a.Outcome, a.Summary = "completed", lang.Text("本轮已完成；CLI 警告和已恢复的工具错误仍保留供排查", "The turn completed. CLI warnings and recovered tool errors are available for investigation.", "Lượt đã hoàn tất; cảnh báo CLI và lỗi công cụ đã khôi phục vẫn được giữ lại để kiểm tra.")
		case "running":
			a.Outcome, a.Summary = "pending", lang.Text("本轮尚未结束，当前文件是执行现场快照", "The turn is still in progress. This report is a snapshot.", "Lượt vẫn đang tiếp diễn; tệp này là ảnh chụp trạng thái thực thi tại thời điểm hiện tại.")
			if pending == 0 {
				a.Unknowns = appendUniqueDiagnostic(a.Unknowns, lang.Text("未观察到正在执行的工具；无法仅凭没有输出区分模型推理等待、网络等待或 CLI 内部阻塞。", "No tools were observed running. Lack of output cannot distinguish model inference, network waits, or a stalled CLI.", "Không thấy công cụ nào đang chạy; việc chưa có đầu ra không đủ để phân biệt mô hình đang suy luận, chờ mạng hay CLI bị nghẽn nội bộ."))
			}
		case "failed":
			if d.Failure != nil {
				a.Summary = d.Failure.Message
				a.Evidence = append(a.Evidence, lang.Text("失败阶段：", "Failure phase: ", "Giai đoạn lỗi: ")+d.Failure.Phase+lang.Text("；分类：", "; code: ", "; mã phân loại: ")+d.Failure.Code)
				if d.Failure.Code != "GENERATION_FAILED" && d.Failure.Code != "CLI_EXIT_NONZERO" && d.Failure.Code != "MISSING_RESULT" {
					a.Outcome = "failure_observed"
				}
				switch d.Failure.Code {
				case "AUTHENTICATION_FAILED", "PERMISSION_DENIED", "RATE_LIMITED", "QUOTA_EXCEEDED", "UPSTREAM_UNAVAILABLE":
					a.Unknowns = appendUniqueDiagnostic(a.Unknowns, lang.Text("上游拒绝或服务异常已被观察到；账号配置、限流规则及服务内部原因需要上游记录确认。", "A provider rejection or error was observed. Check provider logs for account settings, rate limits, or service details.", "Đã ghi nhận từ chối hoặc lỗi từ dịch vụ phía trên; hãy kiểm tra log nhà cung cấp để xác minh cấu hình tài khoản, giới hạn tốc độ hoặc lỗi nội bộ."))
				case "NETWORK_ERROR":
					a.Unknowns = appendUniqueDiagnostic(a.Unknowns, lang.Text("连接失败的具体网络节点或代理原因未被 CLI 暴露。", "The CLI did not identify the network component or proxy that caused the connection failure.", "CLI không cung cấp thông tin điểm mạng hay proxy cụ thể gây lỗi kết nối."))
				case "CLI_EXIT_NONZERO", "MISSING_RESULT", "GENERATION_FAILED":
					a.Unknowns = appendUniqueDiagnostic(a.Unknowns, lang.Text("当前错误能确认执行失败，但不足以单独判定 CLI 内部根因。", "The error confirms the execution failed but does not establish the cause inside the CLI.", "Lỗi này xác nhận quá trình thực thi thất bại nhưng chưa đủ để xác định nguyên nhân gốc bên trong CLI."))
				}
			}
		case "interrupted", "cancelled":
			a.Unknowns = appendUniqueDiagnostic(a.Unknowns, lang.Text("未记录明确的终止发起方；不能认定为用户主动停止。", "The record does not identify what stopped the execution.", "Bản ghi không xác định bên nào đã chấm dứt quá trình thực thi."))
		}
	}
	if len(requestIDs) > 0 {
		a.NextSteps = appendUniqueDiagnostic(a.NextSteps, lang.Text("记录中包含真实 requestId，可据此关联上游模型服务或网关日志。", "Use requestId to correlate provider or gateway logs.", "Dùng requestId để đối chiếu log dịch vụ mô hình phía trên hoặc gateway."))
	}
	if len(traceIDs) > 0 {
		a.NextSteps = appendUniqueDiagnostic(a.NextSteps, lang.Text("记录中包含真实 traceId，可据此关联分布式链路日志。", "Use traceId to correlate distributed tracing logs.", "Dùng traceId để đối chiếu log truy vết phân tán."))
	}
	if d.Status != "completed" && d.Environment != nil && d.Environment.InstanceID != "" {
		a.NextSteps = appendUniqueDiagnostic(a.NextSteps, fmt.Sprintf(lang.Text("可在平台服务端日志检索 diagnostic=%s 与 instance=%s 查看完整后台记录。", "Search platform logs for diagnostic=%s and instance=%s to find the full server record.", "Tìm trong log máy chủ nền tảng với diagnostic=%s và instance=%s để xem bản ghi đầy đủ."), d.GenerationID, d.Environment.InstanceID))
	}
	if d.Truncated {
		a.Unknowns = appendUniqueDiagnostic(a.Unknowns, lang.Text("部分证据已按上限截断；首次错误、起始片段及最近记录已分别保留，截断计数见 dropped。", "Some evidence was truncated. Initial excerpts, recent events, and the first error are retained. See dropped for counts.", "Một phần bằng chứng đã bị cắt ngắn theo giới hạn; đoạn đầu, sự kiện gần đây và lỗi đầu tiên vẫn được giữ nguyên (xem số lượng bị cắt ở mục dropped)."))
	}
	if len(a.Unknowns) > 0 && d.Status != "completed" {
		a.NextSteps = appendUniqueDiagnostic(a.NextSteps, lang.Text("优先检查 firstError、失败/未完成工具（tools）、termination 和 timeline；无法确认的部分以 unknowns 为准。", "Start with firstError, failed or unfinished tools, termination, and timeline. See unknowns for unresolved details.", "Hãy kiểm tra firstError, các công cụ lỗi/chưa xong (tools), termination và timeline trước; các phần chưa xác minh được ghi tại unknowns."))
	}
}

// analyzeDiagnosticTools records tool failure and unfinished-tool evidence,
// collects tool request/trace IDs and returns the number of pending tools.
// Tools still running after the generation stopped are marked unfinished.
func analyzeDiagnosticTools(d *AssistantDiagnostics, a *AssistantDiagnosticAssessment, requestIDs, traceIDs map[string]bool, languages ...locale.Language) int {
	lang := locale.Chinese
	if len(languages) > 0 {
		lang = languages[0]
	}
	toolFailures, pending := 0, 0
	firstFailedTool := ""
	for i := range d.Tools {
		t := &d.Tools[i]
		if t.Status == "failed" {
			toolFailures++
			if firstFailedTool == "" {
				firstFailedTool = fmt.Sprintf(lang.Text("%s（来源：%s）", "%s (source: %s)", "%s (nguồn: %s)"), t.Name, t.Source)
			}
		}
		if t.Status == "running" || t.Status == "unfinished" {
			if d.Status != "running" {
				t.Status = "unfinished"
			}
			pending++
			a.Evidence = append(a.Evidence, fmt.Sprintf(lang.Text("工具 %s（%s，来源：%s）有开始记录，未收到结束记录", "Tool %s (%s, source: %s) started with no completion record.", "Công cụ %s (%s, nguồn: %s) có bản ghi bắt đầu nhưng chưa có bản ghi kết thúc."), t.Name, t.ID, t.Source))
		}
		if t.RequestID != "" {
			requestIDs[t.RequestID] = true
		}
		if t.TraceID != "" {
			traceIDs[t.TraceID] = true
		}
	}
	if toolFailures > 0 {
		a.Evidence = append(a.Evidence, fmt.Sprintf(lang.Text("记录到 %d 次工具失败（首个：%s）；工具错误本身不直接等同于整轮生成失败", "Recorded %d failed tool calls (first: %s). A tool failure may be recovered before the turn ends.", "Ghi nhận %d lần gọi công cụ thất bại (lỗi đầu: %s); lỗi công cụ có thể đã được khắc phục trước khi kết thúc lượt."), toolFailures, firstFailedTool))
	}
	return pending
}

func appendUniqueDiagnostic(items []string, value string) []string {
	for _, item := range items {
		if strings.EqualFold(item, value) {
			return items
		}
	}
	return append(items, value)
}
