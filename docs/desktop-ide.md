# 在桌面 VS Code 打开任务工作区

桌面 VS Code、网页 IDE 和 Agent 访问同一个 Run 的 Docker 工作区。桌面连接通过平台现有的 HTTPS 入口传输 SSH 流量。执行机器主动出站，任务沙箱通过 Docker exec 的标准输入和输出收发数据。平台和沙箱均无需为 SSH 新建监听端口。

## 平台配置

受支持的工作区默认提供桌面连接。HTTPS 代理需允许 WebSocket upgrade，并把桌面和 Runner 的 SSH 路由交给同一个 API 进程。Runner 工作区需要同一版本的 Runner 和 Linux helper。

首版支持 API 本地执行和通过 Runner 执行的 Docker 工作区。Runner 使用共享工作区布局。API 与执行引擎分离部署时，绑定在其他平台进程的工作区暂不可连接。入口遵循现有的工作区写权限，个人工作区仅向所有者开放。会话保活会刷新工作区的使用时间，工作区回收或权限失效会结束连接。

## macOS 连接器试用

1. 安装桌面 VS Code 和微软的 [Remote - SSH](https://marketplace.visualstudio.com/items?itemName=ms-vscode-remote.remote-ssh)。将 **LoopForge Connector.app** 解压到「应用程序」，打开一次以注册 `loopforge://` 链接。
2. 在会话右侧选择「IDE」，再选择「本地 Visual Studio Code」。首次连接到该站点时，连接器会打开浏览器授权页。使用已登录的 LoopForge 账号授权此设备。
3. 连接器会生成专用 SSH 密钥和配置，通过 HTTPS 获取绑定设备密钥及工作区的连接授权，然后调用 VS Code 打开 `/workspace`。后续可以直接点击同一个网页按钮。运行详情的「在 VS Code 打开」也使用同一个连接器。

连接器把专用配置保存在本机 LoopForge 应用目录，通过一条 `Include` 接入 VS Code 使用的 SSH 配置。它读取 VS Code 的全局 `remote.SSH.configFile` 设定，默认使用 `~/.ssh/config`。设备授权有效期为 30 天，单个工作区授权最长 2 小时。连接器通过 HTTPS 获取并校验工作区的 SSH 主机身份。

源码试用可在 macOS 12 或更新版本上使用 Go 和 Apple Command Line Tools 构建。试用包使用本地签名。正式分发需要开发者签名和公证。

~~~sh
scripts/package-desktop-connector.sh darwin-arm64 bin/loopforge-connector-darwin-arm64.zip
~~~

Intel Mac 可将构建目标改成 `darwin-x64`。现有 `agentflow-runner desktop-ssh configure` 命令仍可用于单独配置命令行 SSH。

如果 VS Code Server 尚未安装，Remote - SSH 会部署它。SSH TCP 转发目标限于沙箱本机地址，桌面会话使用现有沙箱用户和权限。
