package web

import "embed"

//go:embed boot.js i18n.js i18n-en.js preferences.css login.html login.js bot-bind.html bot-bind.js bot-approve.html bot-approve.js boot-theme.js gongfeng-oauth-done.html gongfeng-oauth-done.js knowledge-oauth-done.html knowledge-oauth-done.js index.html vscode.html vscode.js vscode.css app.js app assistant-models.css chat-codex.css orchestrate.js bots.css knowledge.js knowledge.css evolution.js evolution.css mcp-setup.txt styles.css assets.css platform.css observability.css artifacts.css sops.css sync.css access.css product-v3.css product-v4.css images/credentials/*.svg images/credentials/kimi-code.png images/loopool-mark.png loopool-mark.svg loopool-logo.svg favicon.ico favicon.png favicon.svg apple-touch-icon.png mcp-icons monaco vendor vscode-web extensions all:native-chat
var Files embed.FS
