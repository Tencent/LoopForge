package httpapi

import (
	"fmt"

	"agentflow/internal/domain"
	"agentflow/internal/locale"
)

// sopStopped mirrors the repo's workspace write rule for LOOP runs.
func sopStopped(run domain.Run) bool {
	if domain.TerminalRunStatus(run.Status) {
		return true
	}
	if run.Status != "waiting" || !run.PauseRequested || run.CancelRequested {
		return false
	}
	for _, node := range run.Nodes {
		if node != nil && node.Status == "running" {
			return false
		}
	}
	return true
}

// borrowedSOPNotice explains why a conversation bound to a LOOP workspace can
// or cannot write, and how to take the run over. Main Bot controls the run with
// the platform run tools; there is no separate LOOP tool.
func borrowedSOPNotice(run domain.Run, lang locale.Language) string {
	switch {
	case domain.TerminalRunStatus(run.Status):
		return fmt.Sprintf(lang.Text("LOOP 运行 %s 已结束（%s）：可以直接改文件、跑命令，已回收的工作区会先恢复快照；改完自己 git push 并开 PR，平台在本轮结束时把它登记到该 LOOP 的需求。", "LOOP run %s ended (%s). You can edit files and run commands. A reclaimed workspace is restored from its snapshot. Push your changes and open a PR. The platform links it to the requirement at the end of the turn.", "Lượt LOOP %s đã kết thúc (%s). Bạn có thể sửa tệp và chạy lệnh (workspace đã thu hồi sẽ tự khôi phục ảnh chụp). Sau khi sửa xong hãy git push và mở PR; nền tảng sẽ liên kết vào yêu cầu khi kết thúc lượt."), run.ID, run.Status)
	case sopStopped(run):
		return fmt.Sprintf(lang.Text("LOOP 运行 %s 已暂停：可以直接改文件、跑命令。改完调用 runs_resume 让 LOOP 带着改动继续并由它交付，或 runs_cancel 取消后自己提交。", "LOOP run %s is paused. You can edit files and run commands. Call runs_resume to continue and let the LOOP deliver it, or call runs_cancel to take over and deliver it yourself.", "Lượt LOOP %s đang tạm dừng. Bạn có thể sửa tệp và chạy lệnh, sau đó gọi runs_resume để LOOP tiếp tục bàn giao hoặc gọi runs_cancel để tự tiếp quản và nộp."), run.ID)
	case run.CancelRequested:
		return fmt.Sprintf(lang.Text("LOOP 运行 %s 正在取消，当前节点停下后就可以改文件，稍后再试。", "LOOP run %s is cancelling. Wait for the current node to stop before editing files.", "Lượt LOOP %s đang hủy; hãy đợi node hiện tại dừng hẳn rồi sửa tệp."), run.ID)
	case run.PauseRequested:
		return fmt.Sprintf(lang.Text("LOOP 运行 %s 正在暂停，当前节点停下后就可以改文件，稍后再试。", "LOOP run %s is pausing. Wait for the current node to stop before editing files.", "Lượt LOOP %s đang tạm dừng; hãy đợi node hiện tại dừng hẳn rồi sửa tệp."), run.ID)
	default:
		return fmt.Sprintf(lang.Text("LOOP 运行 %s（%s）执行中，工作区只能读取。用户要改代码时先 runs_pause 暂停后改、改完 runs_resume；或 runs_cancel 取消后接管自己提交。", "LOOP run %s (%s) is active and the workspace is read-only. To edit, call runs_pause first and then runs_resume when done, or call runs_cancel and take over.", "Lượt LOOP %s (%s) đang chạy nên workspace chỉ đọc. Nếu cần sửa mã hãy gọi runs_pause rồi runs_resume sau khi xong, hoặc runs_cancel để tự tiếp quản."), run.ID, run.Status)
	}
}
