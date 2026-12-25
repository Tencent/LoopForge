package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
)

// Command-hook APIs require a numeric watchdog. Several CLIs allow the tool
// when it fires, so use the largest whole second value safe for Node's signed
// 32-bit millisecond timer and let the hook end itself first.
const conversationApprovalHookWatchdog = 2147483

// Hooks deny once the gateway stays unreachable this long, and in any case
// after the hard limit, which covers waiting for the user to approve an
// external write. Both must stay below every CLI-enforced hook timeout; Kimi
// caps its timeout at 600 seconds and then runs the tool.
const (
	conversationApprovalRetrySeconds = "120"
	conversationApprovalLimitSeconds = "570"
)

// InstallConversationApproval installs only provider-owned hooks. Generated
// scripts contain no credentials; their private gateway capability is supplied
// in the process environment and forwarded through the runner's control link.
func InstallConversationApproval(root, provider string, command CommandSpec) (CommandSpec, error) {
	hook := filepath.Join(root, "native-approval.py")
	if err := os.WriteFile(hook, []byte(conversationApprovalPython), 0600); err != nil {
		return command, err
	}
	launch := "python3 " + shellSingleQuote(hook)
	hooks := map[string]any{"PreToolUse": []any{map[string]any{"matcher": ".*", "hooks": []any{map[string]any{"type": "command", "command": launch, "timeout": conversationApprovalHookWatchdog, "onFailure": "block"}}}}}
	home := AgentCLIHome{Base: root, Rel: "home"}
	switch provider {
	case "codebuddy", "claude-code":
		settings := map[string]any{"hooks": hooks}
		data, _ := json.Marshal(settings)
		path := filepath.Join(root, "native-settings.json")
		if err := os.WriteFile(path, data, 0600); err != nil {
			return command, err
		}
		command.Argv = conversationReplaceFlag(command.Argv, "--settings", path)
	case AgentCLIZCode:
		if err := os.WriteFile(filepath.Join(root, "zcode-resume-model.py"), conversationZCodeResumeScript(), 0600); err != nil {
			return command, err
		}
		// ZCode loads user hooks from this config; retain MCP and the
		// SessionStart hook that removes the short-lived credential file.
		root, err := openAgentCLIHome(home)
		if err != nil {
			return command, err
		}
		data, err := root.ReadFile(zcodeConfigPath)
		root.Close()
		document := map[string]any{}
		if err != nil && !os.IsNotExist(err) {
			return command, err
		}
		if err == nil {
			if err = json.Unmarshal(data, &document); err != nil {
				return command, err
			}
		}
		configured, _ := document["hooks"].(map[string]any)
		if configured == nil {
			configured = map[string]any{}
		}
		events, _ := configured["events"].(map[string]any)
		if events == nil {
			events = map[string]any{}
		}
		events["PreToolUse"] = []any{map[string]any{"matcher": ".*", "hooks": []any{map[string]any{"type": "command", "command": launch, "timeout": conversationApprovalHookWatchdog, "onError": "deny"}}}}
		configured["enabled"], configured["events"] = true, events
		document["hooks"] = configured
		data, _ = json.Marshal(document)
		if err := writeAgentCLIFile(home, zcodeConfigPath, data); err != nil {
			return command, err
		}
	case AgentCLIQoderCN:
		// Qoder CN reads Claude-Code-style hooks from settings.json. Merge the
		// PreToolUse guard so the MCP servers and model selection survive.
		if err := mergeQoderCNSettings(home, func(document map[string]any) {
			configured, _ := document["hooks"].(map[string]any)
			if configured == nil {
				configured = map[string]any{}
			}
			for event, entry := range hooks {
				configured[event] = entry
			}
			document["hooks"] = configured
		}); err != nil {
			return command, err
		}
	case "codex":
		entry := "hooks.PreToolUse=[{hooks=[{type=\"command\",command=" + strconv.Quote(launch+" codex") + ",timeout=" + strconv.Itoa(conversationApprovalHookWatchdog) + "}]}]"
		command.Argv = append(command.Argv[:len(command.Argv)-1], "-c", "features.hooks=true", "-c", entry, command.Argv[len(command.Argv)-1])
	case AgentCLIKimi:
		// Kimi blocks only on exit code 2 and allows any other exit,
		// including an interpreter that is missing or crashed.
		command.AgentCLI.ApprovalCommand = launch + " kimi || exit 2"
	case AgentCLIPi:
		if err := writeAgentCLIFile(home, ".pi/agent/extensions/loopforge-approval.ts", []byte(conversationPiApproval)); err != nil {
			return command, err
		}
	case AgentCLIOpenCode:
		if err := writeAgentCLIFile(home, ".config/opencode/plugins/loopforge-approval.js", []byte(conversationOpenCodeApproval)); err != nil {
			return command, err
		}
		if err := seedOpenCodePluginDependencies(home); err != nil {
			return command, err
		}
		command.environment = mergeEnvironmentMaps(command.environment, map[string]string{openCodeApprovalVersionEnv: "1"})
		if !command.AgentCLI.ReadOnly {
			command.environment["AGENTFLOW_OPENCODE_WORKSPACE_EVENTS"] = "1"
		}
	case AgentCLICursor:
		// Cursor's preToolUse hook covers native reads, edits and shell alike.
		data, _ := json.Marshal(map[string]any{"version": 1, "hooks": map[string]any{"preToolUse": []any{map[string]any{"command": launch + " cursor", "timeout": conversationApprovalHookWatchdog, "failClosed": true}}}})
		if err := writeAgentCLIFile(home, ".cursor/hooks.json", data); err != nil {
			return command, err
		}
	case AgentCLIAntigravity:
		agyHooks := map[string]any{"loopforge-approval": map[string]any{"PreToolUse": []any{map[string]any{"matcher": ".*", "hooks": []any{map[string]any{"type": "command", "command": launch + " agy", "timeout": conversationApprovalHookWatchdog}}}}}}
		data, _ := json.Marshal(agyHooks)
		if err := writeAgentCLIFile(home, ".gemini/config/hooks.json", data); err != nil {
			return command, err
		}

	case AgentCLIDeepSeek:
		return installConversationDSHPlugin(root, command, conversationDSHApproval)
	default:
		return command, fmt.Errorf("CLI %s 缺少原生审批适配", provider)
	}
	return command, nil
}

func installConversationDSHPlugin(root string, command CommandSpec, source string) (CommandSpec, error) {
	if len(command.Argv) < 3 {
		return command, fmt.Errorf("invalid DeepSeek Harness invocation")
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return command, err
	}
	defer dir.Close()
	const module = "dsh-approval.mjs"
	const patchFile = "dsh-approval.json"
	if err := dir.WriteFile(module, []byte(source), 0600); err != nil {
		return command, err
	}
	patch, _ := json.Marshal([]any{map[string]any{"insert": []any{map[string]any{
		"id": "loopforge-conversation-hooks", "name": filepath.Join(root, module),
	}}}})
	if err := dir.WriteFile(patchFile, patch, 0600); err != nil {
		return command, err
	}
	command.Argv = append(append(append([]string{}, command.Argv[:3]...), "--patch", filepath.Join(root, patchFile)), command.Argv[3:]...)
	return command, nil
}

// OpenCode installs @opencode-ai/plugin from npm into every config directory
// and loads no plugin until that install ends. A fresh conversation HOME made
// the first turn wait minutes, or indefinitely without registry access. The
// approval plugin imports nothing, so declare the package already installed;
// OpenCode skips the install when node_modules exists and both manifests name
// it. A HOME with any of these entries keeps OpenCode's own install, which
// local plugins importing the package may rely on. node_modules is created
// last, so an interrupted seed leaves that install in place.
const openCodePluginNodeModules = ".config/opencode/node_modules"

var openCodePluginDependencyFiles = []struct{ rel, data string }{
	{".config/opencode/package.json", `{"dependencies":{"@opencode-ai/plugin":"*"}}`},
	{".config/opencode/package-lock.json", `{"lockfileVersion":3,"requires":true,"packages":{"":{"dependencies":{"@opencode-ai/plugin":"*"}}}}`},
}

func seedOpenCodePluginDependencies(home AgentCLIHome) error {
	root, err := openAgentCLIHome(home)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, rel := range []string{openCodePluginNodeModules, openCodePluginDependencyFiles[0].rel, openCodePluginDependencyFiles[1].rel} {
		if _, err := root.Lstat(rel); err == nil {
			return nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, file := range openCodePluginDependencyFiles {
		f, err := root.OpenFile(file.rel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = f.WriteString(file.data)
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}
		if err != nil {
			return err
		}
	}
	return root.Mkdir(openCodePluginNodeModules, 0o700)
}

func conversationReplaceFlag(argv []string, name, value string) []string {
	for i := 1; i < len(argv)-1; i++ {
		if argv[i] == name {
			argv[i+1] = value
			return argv
		}
	}
	return append(argv[:1], append([]string{name, value}, argv[1:]...)...)
}

const conversationApprovalPython = `import json,os,sys,time,uuid,urllib.request,urllib.error
allowed=False
reason="原生工具审批服务不可用，操作未执行"
limit=time.monotonic()+` + conversationApprovalLimitSeconds + `
deadline=min(limit,time.monotonic()+` + conversationApprovalRetrySeconds + `)
def wait():
    time.sleep(max(0,min(1,deadline-time.monotonic())))
try:
    event=json.load(sys.stdin)
    name=event.get("tool_name") or event.get("toolName") or event.get("tool",{}).get("name") or event.get("toolCall",{}).get("name") or event.get("hook_event_name","")
    arguments=event.get("tool_input",event.get("toolInput",event.get("input",event.get("arguments",event.get("toolCall",{}).get("args",{})))))
    params={"id":uuid.uuid4().hex,"name":name,"input":arguments}
    if len(sys.argv)>1 and sys.argv[1]=="codex":
        params["subagent"]=bool(event.get("agent_id") or event.get("agent_type"))
    elif len(sys.argv)>1 and sys.argv[1]=="kimi" and name=="Agent":
        params["toolCallId"]=event.get("tool_call_id") or event.get("toolCallId","")
    payload={"jsonrpc":"2.0","id":1,"method":"agentflow/nativeApproval","params":params}
    url=os.environ["AGENTFLOW_NATIVE_APPROVAL_URL"]
    while True:
        remaining=deadline-time.monotonic()
        if remaining<=0:
            reason="平台网关长时间不可用，操作未执行"
            break
        try:
            request=urllib.request.Request(url,json.dumps(payload).encode(),{"Content-Type":"application/json"})
            with urllib.request.urlopen(request,timeout=min(20,remaining)) as response: rpc=json.load(response)
        except urllib.error.HTTPError as error:
            if error.code not in (408,429,502,503,504): break
            wait()
            continue
        except (urllib.error.URLError,TimeoutError,OSError):
            wait()
            continue
        result=rpc.get("result",{})
        if rpc.get("error"):
            reason="本阶段已结束，审批已失效"
            break
        if result.get("pending") is True:
            # Waiting for the user: the gateway is reachable, so restart the
            # unreachable-gateway timer; the platform bounds the wait itself.
            deadline=min(limit,time.monotonic()+` + conversationApprovalRetrySeconds + `)
            wait()
            continue
        allowed=result.get("allow") is True
        reason=result.get("reason",reason)
        break
except Exception:
    pass
if len(sys.argv)>1 and sys.argv[1]=="agy":
    print(json.dumps({"decision":"allow" if allowed else "deny","reason":reason}))
elif len(sys.argv)>1 and sys.argv[1]=="cursor":
    print(json.dumps({"permission":"allow" if allowed else "deny","user_message":reason,"agent_message":reason}))
else:
    print(json.dumps({"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"allow" if allowed else "deny","permissionDecisionReason":reason}}))
if not allowed:
    print(reason,file=sys.stderr)
    sys.exit(2)
`

const conversationApprovalJS = `import {randomUUID} from "node:crypto";
async function approve(name,input,signal) {
  const payload=JSON.stringify({jsonrpc:"2.0",id:1,method:"agentflow/nativeApproval",params:{id:randomUUID(),name,input}});
  const limit=Date.now()+` + conversationApprovalLimitSeconds + `*1000;
  let deadline=Math.min(limit,Date.now()+` + conversationApprovalRetrySeconds + `*1000);
  for(;;) {
    if(signal?.aborted) throw new Error("本轮已停止");
    const remaining=deadline-Date.now();
    if(remaining<=0) throw new Error("平台网关长时间不可用，操作未执行");
    let rpc;
    try {
      const timeout=AbortSignal.timeout(Math.min(20000,remaining));
      const response=await fetch(process.env.AGENTFLOW_NATIVE_APPROVAL_URL,{method:"POST",headers:{"content-type":"application/json"},body:payload,signal:signal?AbortSignal.any([signal,timeout]):timeout});
      if(!response.ok) {
        if(![408,429,502,503,504].includes(response.status)) throw Object.assign(new Error("本阶段已结束，审批已失效"),{terminal:true});
      } else { rpc=await response.json(); }
    } catch(error) {
      if(error.terminal) throw error;
      if(signal?.aborted) throw new Error("本轮已停止");
    }
    if(rpc) {
      if(rpc.error) throw new Error("本阶段已结束，审批已失效");
      if(rpc.result?.pending!==true) {
        if(rpc.result?.allow!==true) throw new Error(rpc.result?.reason||"操作未批准");
        return;
      }
      deadline=Math.min(limit,Date.now()+` + conversationApprovalRetrySeconds + `*1000);
    }
    await new Promise(resolve=>setTimeout(resolve,Math.max(0,Math.min(1000,deadline-Date.now()))));
  }
}
`
const conversationPiApproval = conversationApprovalJS + `
export default function(pi) {
  // Codemode runs in QuickJS without filesystem/network access. Its nested
  // calls enter this same tool_call pipeline, where each concrete tool is
  // checked separately. Checking the wrapper would block platform MCP reads.
  pi.on("tool_call",async(event,ctx)=>{if(event.toolName==="codemode")return;try{await approve(event.toolName,event.input,ctx.signal)}catch(error){return {block:true,reason:String(error.message)}}});
}
`
const conversationOpenCodeApproval = conversationApprovalJS + `
// The run command prints a task part only when execution ends. Publish the
// native call ID when the approved task actually enters execution.
function reportTaskStart(tool, id, sessionID, input) {
  if(tool!=="task" || !id)return;
  process.stdout.write(JSON.stringify({type:"tool_use",sessionID,part:{
    tool,callID:id,state:{status:"running",input},
  }})+"\n");
}
// Early V1 releases require a function, while V2 loads a setup object.
const v1=async()=>{
  // The headless V1 subscriber can miss events in a conversation workspace.
  // Read the same native bus from inside the workspace instance.
  const observeWorkspace=process.env.AGENTFLOW_OPENCODE_WORKSPACE_EVENTS==="1";
  let sessionID="";
  const sessions=new Set();
  const deltaTypes=new Map();
  function emit(type, payload={}) {
    process.stdout.write(JSON.stringify({type,sessionID,loopforge_native:true,...payload})+"\n");
  }
  return {
    "tool.execute.before":async(input,output)=>{
      await approve(input.tool,output.args);
      if(!sessionID) reportTaskStart(input.tool,input.callID,input.sessionID,output.args);
    },
    event:async({event})=>{
      const {type,properties={}}=event;
      if(!sessionID && type==="message.updated" && properties.info?.role==="user") {
        sessionID=properties.info.sessionID||properties.sessionID||"";
        if(sessionID) {
          sessions.add(sessionID);
          if(observeWorkspace) emit("loopforge_opencode_observer");
        }
      }
      if(!sessionID) return;
      if(type==="session.created" && sessions.has(properties.info?.parentID)) {
        sessions.add(properties.info.id);
      }
      if(type==="message.part.updated") {
        const part=properties.part;
        if(!sessions.has(part?.sessionID)) return;
        if(!observeWorkspace && part.sessionID===sessionID && part.tool!=="task") return;
        const origin={part,sessionID:part.sessionID};
        switch(part.type) {
          case "tool":
            if(part.tool==="task" && part.state.metadata?.sessionId) sessions.add(part.state.metadata.sessionId);
            if(part.state.status!=="pending") emit("tool_use",origin);
            break;
          case "text":
          case "reasoning":
            if(part.time?.end) {
              deltaTypes.delete(part.id);
              emit(part.type,origin);
            } else {
              deltaTypes.set(part.id,part.type);
            }
            break;
          case "step-finish":
            if(part.sessionID===sessionID) emit("step_finish",origin);
            break;
        }
      } else if(type==="message.part.delta" && properties.field==="text" && sessions.has(properties.sessionID)) {
        const kind=deltaTypes.get(properties.partID);
        if(kind) emit(kind+"_delta",{sessionID:properties.sessionID,part:{id:properties.partID,text:properties.delta}});
      } else if(observeWorkspace && properties.sessionID===sessionID) {
        if(type==="session.error" && properties.error) {
          emit("error",{error:properties.error});
        } else if(type==="session.status" && properties.status?.type==="idle") {
          emit("result");
        }
      }
    },
  };
};
const v2={
  id:"loopforge.approval",
  async setup(ctx) {
    await ctx.tool.hook("execute.before",async(event)=>{
      await approve(event.tool,event.input);
      reportTaskStart(event.tool,event.id,event.sessionID,event.input);
    });
  },
};
export default process.env.` + openCodeApprovalVersionEnv + `==="2"?v2:v1;
`
const conversationDSHSubagentEvents = `
  const children=new Set();
  function emit(taskId,event) {
    process.stdout.write(JSON.stringify({type:"loopforge_subagent_activity",taskId,event})+"\n");
  }
  ctx.on("subagent/start",info=>{
    if(info.local) children.add(info.id);
  });
  ctx.on("agent/assistant-stream",({agent,frame})=>{
    if(!children.has(agent.id) || frame.type!=="chunk")return;
    const {chunk}=frame;
    const block=frame.attemptId+":"+chunk.index;
    if(chunk.type==="text-delta" || chunk.type==="reasoning-delta") {
      emit(agent.id,{type:chunk.type==="text-delta"?"text_delta":"thinking_delta",block,text:chunk.text});
    }
  });
  ctx.on("session/event",(session,event)=>{
    if(!children.has(session.id))return;
    const {data}=event;
    switch(event.type) {
      case "assistant/message":
        for(const block of data.message.content) {
          if(block.type==="text" || block.type==="reasoning") {
            emit(session.id,{type:block.type==="text"?"text":"thinking",text:block.text});
          }
        }
        break;
      case "tool/call": {
        let input=data.arguments;
        try { input=JSON.parse(input); } catch {}
        emit(session.id,{type:"tool_call",callId:data.callId,tool:data.name,input});
        break;
      }
      case "tool/result":
        if(event.surfaceOp==="append") {
          emit(session.id,{type:"tool_result",callId:data.message.toolCallId,failed:data.message.isError===true});
        }
        break;
    }
  });
  ctx.on("subagent/end",info=>{
    children.delete(info.id);
    const summary=(info.lastAssistantMessage??[]).filter(block=>block.type==="text").map(block=>block.text).join("\n");
    process.stdout.write(JSON.stringify({type:"loopforge_subagent_end",taskId:info.id,reason:info.stopReason,summary})+"\n");
  });
`
const conversationDSHObserver = "export function apply(ctx) {\n" + conversationDSHSubagentEvents + "}\n"

const conversationDSHApproval = conversationApprovalJS + `
export const inject=["tools"];
export function apply(ctx) {
` + conversationDSHSubagentEvents + `
  ctx.on("tools/pre-execute",async(exec,next)=>{
    try { await approve(exec.name,exec.arguments,exec.signal); return next(); }
    catch(error) { return {kind:"deny",reason:String(error.message)}; }
  });
}
`
