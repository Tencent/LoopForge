package domain

import (
	"strings"
	"testing"
)

// AC-07 / AC-08 / AC-09：保存期 Dockerfile B 级语法与结构校验（Q17/Q20）。
// 离线纯解析：不执行指令、不访问网络、不产生构建副作用。
func TestValidateDockerfileSyntax(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		wantErr string // empty means must pass
	}{
		// AC-09：合法内容（含未锁镜像版本与 root 用户）通过。
		{"simple", "FROM alpine:3.20\nCMD [\"sleep\", \"1\"]\n", ""},
		{"valid ARG before FROM", "ARG NODE_VERSION=22\nFROM node:${NODE_VERSION}-bookworm-slim\nENV NODE_ENV=production\nUSER root\n", ""},
		{"multi-stage", "FROM golang AS build\nWORKDIR /src\nCOPY . .\nRUN make\n\nFROM alpine:3.20\nCOPY --from=0 /bin/app /app\n", ""},
		{"multi-stage by name", "FROM golang AS build\nRUN make\nFROM scratch\nCOPY --from=build /out/app /app\n", ""},
		{"copy from external image", "FROM alpine\nCOPY --from=nginx:latest /etc/nginx/nginx.conf /nginx.conf\n", ""},
		{"flags allowed", "FROM alpine\nCOPY --chown=1000:1000 app.conf /etc/app.conf\nRUN --mount=type=cache,target=/root/.cache go build ./...\n", ""},
		{"lowercase instructions", "from alpine\nrun echo hi\n", ""},
		{"heredoc body unchecked", "FROM alpine\nCOPY <<EOF /tmp/x\nRUNN inside heredoc\nEOF\n", ""},
		{"escaped quote is not unbalanced", "FROM alpine\nLABEL a=\"b\\\"c\"\nRUN echo \"say \\\"hi\\\"\"\n", ""},
		{"crlf with continuation", "FROM alpine:3.20\r\nRUN apt-get update && \\\r\n    apt-get install -y curl\r\n", ""},
		{"crlf with 3+ line continuation", "FROM alpine:3.20\r\nRUN apt-get update && \\\r\n    apt-get install -y curl && \\\r\n    apt-get clean\r\n", ""},
		{"crlf unclosed continuation at EOF", "FROM alpine:3.20\r\nRUN echo hi \\\r\n", "结构错误"},
		// M-3 / Q20：Docker 官方文档 Format 示例——续行中的整行注释在解析前被移除，
		// 不参与续行拼接，注释行自身也不支持续行符。
		{"comment line inside continuation", "FROM ubuntu:22.04\nRUN apt-get update \\\n# comment\n    && apt-get install -y curl\n", ""},
		{"indented comment inside multi-line continuation", "FROM alpine:3.20\nRUN echo one \\\n   # first comment \\\n# second comment\n    && echo two \\\n    # trailing comment\n    && echo three\n", ""},
		{"crlf comment line inside continuation", "FROM alpine:3.20\r\nRUN echo one \\\r\n# comment\r\n    && echo two\r\n", ""},
		{"unclosed continuation still rejected with comment lines", "FROM alpine\nRUN echo one \\\n# only comment to EOF\n", "结构错误"},
		{"unknown instruction after commented continuation keeps line number", "FROM alpine\nRUN echo one \\\n# comment\n    && echo two\nRUNN bad\n", "Dockerfile 第 5 行"},
		// M-4 / Q20 / AC-18：续行行尾 `\` 后的空格或制表符不影响续行识别（与首行分支及 Docker 解析一致）。
		{"trailing space after backslash on continuation line", "FROM alpine:3.20\nRUN echo one && \\\n    echo two \\ \n    && echo three\n", ""},
		{"trailing tab after backslash on continuation line", "FROM alpine:3.20\nRUN echo one && \\\n    echo two \\\t\n    && echo three\n", ""},
		// AC-07：空白正文缺少 FROM。
		{"blank", "   \n\t\n", "缺少有效 FROM"},
		// AC-08：非法指令，定位到行。
		{"unknown instruction", "# comment\nFROM alpine:3.20\nRUNN echo hi\n", "Dockerfile 第 3 行"},
		{"missing FROM with instructions", "RUN echo hi\n", "缺少有效 FROM"},
		{"no FROM at all", "ARG X=1\nLABEL a=b\n", "缺少有效 FROM"},
		{"non-ARG before FROM", "ENV A=1\nFROM alpine\n", "缺少有效 FROM"},
		// 可静态识别的结构错误。
		{"copy from stage out of range", "FROM golang AS build\nFROM alpine\nCOPY --from=2 /x /y\n", "结构错误"},
		{"unclosed continuation", "FROM alpine\nRUN echo \\\n", "结构错误"},
		{"FROM without image", "FROM\n", "Dockerfile 第 1 行"},
		{"instruction without arguments", "FROM alpine\nLABEL\n", "Dockerfile 第 2 行"},
		{"broken JSON exec array", "FROM alpine\nCMD [\"echo\", \"hi\"\n", "Dockerfile 第 2 行"},
		{"unbalanced quotes", "FROM alpine\nRUN echo \"oops\n", "Dockerfile 第 2 行"},
		{"no instruction", "FROM alpine\n- weird\n", "Dockerfile 第 2 行"},
	} {
		err := ValidateDockerfileSyntax(tc.content)
		if tc.wantErr == "" {
			if err != nil {
				t.Errorf("%s: expected pass, got %v", tc.name, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: expected error %q, got none", tc.name, tc.wantErr)
			continue
		}
		if !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%s: error %q does not mention %q", tc.name, err.Error(), tc.wantErr)
		}
	}
}
