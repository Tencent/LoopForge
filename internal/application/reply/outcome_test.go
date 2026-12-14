package reply

import "testing"

func TestAssistantStepFindingInColonWidth(t *testing.T) {
	for _, tc := range []struct {
		verb, object string
		want         bool
	}{
		{"确认", "范围:为端口冲突", true},
		{"确认", "范围：为端口冲突", true},
		{"确认", "范围:后全绿", true},
		{"确认", "范围：后全绿", true},
		{"检查", "范围:配置文件和测试", false},
		{"检查", "范围：配置文件和测试", false},
		{"修改", "范围：后确保接口没问题", false},
		{"修改", "范围:后确保接口没问题", false},
		// A colon after a scope noun that lists bare names, either width.
		{"查看", "现在的配置：端口和超时", false},
		{"查看", "现在的配置:端口和超时", false},
		{"查看", "日志：端口冲突和超时", true},
		{"查看", "现在的配置：超时太短", true},
		{"查看", "现在的配置：端口已占用", true},
		// The enumeration comma 、 joins the listed parts as well; a part
		// that names a state ("端口冲突") still states the finding.
		{"查看", "现在的配置：端口、超时、并发", false},
		{"查看", "日志:端口、超时", false},
		{"查看", "参数：并发、重试次数", false},
		{"查看", "日志：端口冲突、超时", true},
		{"查看", "现在的配置：端口冲突、超时", true},
		// 为 after an analysing verb is a verdict only when it names a cause.
		{"分析", "为三大类", false},
		{"对比", "为表格", false},
		{"分析", "为端口冲突导致", true},
		{"确认", "为端口冲突", true},
		{"整理", "为端口冲突导致的问题清单", false},
	} {
		if got := stepFindingIn(tc.verb, tc.object); got != tc.want {
			t.Errorf("stepFindingIn(%q, %q) = %v, want %v", tc.verb, tc.object, got, tc.want)
		}
	}
}

// A colon or 、 list made only of state names reports what the run found and
// is the answer. Reviewing head 61670b95 showed the list was still read as a
// plan for every state besides 报错/超时/失败, so "查看日志：报错、卡住" was
// retried and the answer was lost.

func TestStepColonLists(t *testing.T) {
	for _, tc := range []struct {
		object, list string
		want         bool
	}{
		{"日志", "报错、卡住", false},
		{"日志", "超时、重启", false},
		{"日志", "内存溢出、连接重置", false},
		{"日志", "端口、超时", true},
		{"现在的配置", "端口、超时、并发", true},
	} {
		if got := stepColonLists(tc.object, tc.list); got != tc.want {
			t.Errorf("stepColonLists(%q, %q) = %v, want %v", tc.object, tc.list, got, tc.want)
		}
	}
}
